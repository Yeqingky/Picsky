// Package s3 实现 S3 兼容对象存储驱动 (AWS S3 / MinIO / R2 等).
// 只依赖 AWS SDK 的 S3 客户端、静态凭据与基础 aws 包, 不使用 config / manager 等上层模块.
package s3

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"path"
	"strconv"
	"strings"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/credentials"
	awss3 "github.com/aws/aws-sdk-go-v2/service/s3"
	s3types "github.com/aws/aws-sdk-go-v2/service/s3/types"
	smithyhttp "github.com/aws/smithy-go/transport/http"

	"github.com/yeqingky/Picsky/internal/storage"
)

const (
	driverType = "s3"

	// maxListObjects 是单次列举的对象上限, 防止异常后端拖垮进程.
	maxListObjects = 200000

	// pathStyle 与 virtualHosted 是策略配置中的寻址方式取值.
	pathStyle    = "true"
	virtualStyle = "false"
)

func init() {
	storage.Register(storage.Spec{
		Type:              driverType,
		Label:             "S3 兼容",
		Capabilities:      []string{"upload", "delete", "overwrite", "stat", "list", "read"},
		DistributionModes: []string{storage.DistributionLocal, storage.DistributionRemote},
		ConfigFields: []storage.Field{
			{Name: "endpoint", Label: "服务地址", Placeholder: "https://s3.example.com (AWS S3 可留空)"},
			{Name: "region", Label: "区域", Placeholder: "us-east-1 (可选)"},
			{Name: "bucket", Label: "存储桶", Required: true, Placeholder: "my-bucket"},
			{
				Name:     "path_style",
				Label:    "寻址方式",
				Required: true,
				Type:     "select",
				Options: []storage.FieldOption{
					{Value: pathStyle, Label: "Path Style(路径)"},
					{Value: virtualStyle, Label: "Virtual Hosted Style(虚拟主机)"},
				},
			},
		},
		SecretFields: []storage.Field{
			{Name: "access_key", Label: "Access Key ID", Required: true},
			{Name: "secret_key", Label: "Secret Access Key", Required: true},
		},
	}, newAdapter)
}

type adapter struct {
	client    *awss3.Client
	bucket    string
	baseURL   *url.URL
	pathStyle bool
}

func newAdapter(opts storage.Options) (storage.Adapter, error) {
	region := strings.TrimSpace(opts.Config["region"])
	if region == "" {
		// 部分 S3 兼容服务不需要区域; SDK 签名仍需要一个值, 使用通用默认区域.
		region = "us-east-1"
	}
	bucket := strings.TrimSpace(opts.Config["bucket"])
	if bucket == "" {
		return nil, errors.New("S3 存储桶 (bucket) 必填")
	}
	if strings.ContainsAny(bucket, "/\\") {
		return nil, errors.New("S3 存储桶名称不能包含路径分隔符")
	}
	accessKey := strings.TrimSpace(opts.Secrets["access_key"])
	secretKey := strings.TrimSpace(opts.Secrets["secret_key"])
	if accessKey == "" || secretKey == "" {
		return nil, errors.New("S3 Access Key ID 与 Secret Access Key 必填")
	}

	usePathStyle := true
	if raw := strings.TrimSpace(opts.Config["path_style"]); raw != "" {
		value, err := strconv.ParseBool(raw)
		if err != nil {
			return nil, errors.New("S3 寻址方式配置无效")
		}
		usePathStyle = value
	}
	endpoint, baseURL, err := parseEndpoint(opts.Config["endpoint"], region)
	if err != nil {
		return nil, err
	}

	cfg := aws.Config{
		Region:                     region,
		Credentials:                credentials.NewStaticCredentialsProvider(accessKey, secretKey, ""),
		HTTPClient:                 &http.Client{Timeout: 5 * time.Minute},
		RequestChecksumCalculation: aws.RequestChecksumCalculationWhenRequired,
		ResponseChecksumValidation: aws.ResponseChecksumValidationWhenRequired,
	}
	client := awss3.NewFromConfig(cfg, func(options *awss3.Options) {
		if endpoint != "" {
			options.BaseEndpoint = aws.String(endpoint)
		}
		options.UsePathStyle = usePathStyle
	})

	return &adapter{
		client:    client,
		bucket:    bucket,
		baseURL:   baseURL,
		pathStyle: usePathStyle,
	}, nil
}

// parseEndpoint 校验自定义服务地址; 留空时使用 AWS S3 默认地址.
func parseEndpoint(raw, region string) (string, *url.URL, error) {
	value := strings.TrimSpace(raw)
	if value == "" {
		return "", &url.URL{Scheme: "https", Host: "s3." + region + ".amazonaws.com"}, nil
	}
	parsed, err := url.Parse(value)
	if err != nil {
		return "", nil, fmt.Errorf("S3 服务地址非法: %w", err)
	}
	if parsed.Scheme != "http" && parsed.Scheme != "https" {
		return "", nil, errors.New("S3 服务地址必须以 http:// 或 https:// 开头")
	}
	if parsed.Host == "" {
		return "", nil, errors.New("S3 服务地址缺少主机名")
	}
	if parsed.RawQuery != "" || parsed.Fragment != "" {
		return "", nil, errors.New("S3 服务地址不能包含查询参数或片段")
	}
	parsed.Path = strings.TrimRight(parsed.Path, "/")
	return parsed.String(), parsed, nil
}

func (a *adapter) Type() string { return driverType }

func (a *adapter) Capabilities() storage.Capability {
	return storage.CapUpload | storage.CapDelete | storage.CapOverwrite | storage.CapStat | storage.CapList | storage.CapRead
}

// FileURL 返回对象在 S3 上的访问链接; 仅在本地分发模式下由上层保存到记录.
func (a *adapter) FileURL(key string) (string, error) {
	if err := storage.ValidateObjectKey(key); err != nil {
		return "", err
	}
	target := *a.baseURL
	key = strings.TrimLeft(key, "/")
	if a.pathStyle {
		target.Path = path.Join(target.Path, a.bucket, key)
	} else {
		target.Host = a.bucket + "." + target.Host
		target.Path = path.Join(target.Path, key)
	}
	target.RawQuery = ""
	target.Fragment = ""
	return target.String(), nil
}

func (a *adapter) Put(ctx context.Context, key string, body io.Reader, size int64, contentType string) (storage.PutResult, error) {
	if err := storage.ValidateObjectKey(key); err != nil {
		return storage.PutResult{}, err
	}
	if err := storage.CheckObjectAbsent(ctx, a.Stat, key); err != nil {
		return storage.PutResult{}, err
	}
	input := &awss3.PutObjectInput{
		Bucket:        aws.String(a.bucket),
		Key:           aws.String(storage.NormalizeObjectKey("", key)),
		Body:          body,
		ContentLength: aws.Int64(size),
	}
	if value := strings.TrimSpace(contentType); value != "" {
		input.ContentType = aws.String(value)
	}
	if _, err := a.client.PutObject(ctx, input); err != nil {
		return storage.PutResult{}, fmt.Errorf("上传对象失败: %w", err)
	}
	return storage.PutResult{}, nil
}

func (a *adapter) Stat(ctx context.Context, key string) (storage.ObjectInfo, error) {
	if err := storage.ValidateObjectKey(key); err != nil {
		return storage.ObjectInfo{}, err
	}
	out, err := a.client.HeadObject(ctx, &awss3.HeadObjectInput{
		Bucket: aws.String(a.bucket),
		Key:    aws.String(storage.NormalizeObjectKey("", key)),
	})
	if err != nil {
		if notFound(err) {
			return storage.ObjectInfo{}, storage.ErrNotFound
		}
		return storage.ObjectInfo{}, fmt.Errorf("查询对象失败: %w", err)
	}
	size := int64(0)
	if out.ContentLength != nil {
		size = *out.ContentLength
	}
	info := storage.ObjectInfo{Key: strings.Trim(key, "/"), Size: size}
	if out.LastModified != nil {
		info.ModTime = *out.LastModified
	}
	return info, nil
}

func (a *adapter) Delete(ctx context.Context, key string) error {
	if err := storage.ValidateObjectKey(key); err != nil {
		return err
	}
	_, err := a.client.DeleteObject(ctx, &awss3.DeleteObjectInput{
		Bucket: aws.String(a.bucket),
		Key:    aws.String(storage.NormalizeObjectKey("", key)),
	})
	if err != nil && !notFound(err) {
		return fmt.Errorf("删除对象失败: %w", err)
	}
	return nil
}

func (a *adapter) List(ctx context.Context, prefix string) ([]storage.ObjectInfo, error) {
	if err := storage.ValidatePrefix(prefix); err != nil {
		return nil, err
	}
	basePrefix := storage.NormalizeObjectKey("", strings.TrimSpace(prefix))
	listPrefix := basePrefix
	if listPrefix != "" {
		listPrefix += "/"
	}
	objects := make([]storage.ObjectInfo, 0, 64)
	var token *string
	for {
		out, err := a.client.ListObjectsV2(ctx, &awss3.ListObjectsV2Input{
			Bucket:            aws.String(a.bucket),
			Prefix:            aws.String(listPrefix),
			ContinuationToken: token,
			MaxKeys:           aws.Int32(1000),
		})
		if err != nil {
			return nil, fmt.Errorf("列举对象失败: %w", err)
		}
		for _, object := range out.Contents {
			if object.Key == nil {
				continue
			}
			key := strings.Trim(*object.Key, "/")
			if key == "" || strings.HasSuffix(*object.Key, "/") {
				continue
			}
			info := storage.ObjectInfo{Key: key}
			if object.Size != nil {
				info.Size = *object.Size
			}
			if object.LastModified != nil {
				info.ModTime = *object.LastModified
			}
			objects = append(objects, info)
			if len(objects) > maxListObjects {
				return nil, fmt.Errorf("列举对象超过上限 %d, 请缩小扫描范围", maxListObjects)
			}
		}
		if out.IsTruncated == nil || !*out.IsTruncated || out.NextContinuationToken == nil || *out.NextContinuationToken == "" {
			break
		}
		token = out.NextContinuationToken
	}
	return objects, nil
}

func (a *adapter) Read(ctx context.Context, key string) (io.ReadCloser, error) {
	if err := storage.ValidateObjectKey(key); err != nil {
		return nil, err
	}
	out, err := a.client.GetObject(ctx, &awss3.GetObjectInput{
		Bucket: aws.String(a.bucket),
		Key:    aws.String(storage.NormalizeObjectKey("", key)),
	})
	if err != nil {
		if notFound(err) {
			return nil, storage.ErrNotFound
		}
		return nil, fmt.Errorf("读取对象失败: %w", err)
	}
	return out.Body, nil
}

// CheckScan 在扫描前列举一个对象, 校验凭据与存储桶访问权限.
func (a *adapter) CheckScan(ctx context.Context) error {
	_, err := a.client.ListObjectsV2(ctx, &awss3.ListObjectsV2Input{
		Bucket:  aws.String(a.bucket),
		MaxKeys: aws.Int32(1),
	})
	if err != nil {
		return fmt.Errorf("校验 S3 访问权限失败: %w", err)
	}
	return nil
}

// Test 写入并删除一个探测对象.
func (a *adapter) Test(ctx context.Context, prefix string) error {
	suffix, err := storage.RandomString(8)
	if err != nil {
		return err
	}
	key := storage.NormalizeObjectKey(prefix, "picsky-probe-"+suffix+".txt")
	content := []byte("picsky connectivity test")
	if _, err := a.Put(ctx, key, bytes.NewReader(content), int64(len(content)), "text/plain"); err != nil {
		return err
	}
	return a.Delete(ctx, key)
}

// notFound 判断 S3 响应是否为对象或存储桶不存在.
func notFound(err error) bool {
	var notFoundErr *s3types.NotFound
	var noSuchKeyErr *s3types.NoSuchKey
	if errors.As(err, &notFoundErr) || errors.As(err, &noSuchKeyErr) {
		return true
	}
	var responseErr *smithyhttp.ResponseError
	return errors.As(err, &responseErr) && responseErr.HTTPStatusCode() == http.StatusNotFound
}
