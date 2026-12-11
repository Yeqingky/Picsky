import { useQuery } from '@tanstack/react-query';
import { useTranslation } from 'react-i18next';
import * as echarts from 'echarts/core';
import type * as ECharts from 'echarts';
import { BarChart, PieChart } from 'echarts/charts';
import { GridComponent, LegendComponent, TooltipComponent } from 'echarts/components';
import { CanvasRenderer } from 'echarts/renderers';
import { Chart, ChartPalette } from '@cloudflare/kumo/components/chart';
import type { KumoChartOption } from '@cloudflare/kumo/components/chart';
import { adminStatsApi } from '../../api';
import { useThemeMode } from '../../theme/ThemeModeProvider';
import { PageHeader } from '../../components/PageHeader';
import { EmptyState, ErrorState } from '../../components/States';
import { ChartSkeleton, NumberCardsSkeleton } from '../../components/skeletons';
import { Card, CardContent } from '../../components/ui/card';
import { formatBytes, formatNumber } from '../../utils/format';

echarts.use([BarChart, PieChart, GridComponent, LegendComponent, TooltipComponent, CanvasRenderer]);
const echartsRuntime = echarts as unknown as typeof ECharts;

const CHART_HEIGHT = 280;
const KUMO_CATEGORICAL_COLORS = 6;
const POLICY_EXTRA_LIGHT_COLORS = [
  '#2E9E6B',
  '#64748B',
  '#0E9BB8',
  '#B8436A',
  '#94A32E',
  '#8B5E3C',
];
const POLICY_EXTRA_DARK_COLORS = ['#57C68F', '#94A3B8', '#3BB7D2', '#E07C9E', '#B4C24E', '#C08A6E'];

/** 优先使用 Kumo 分类色板, 策略数量超过其色数后使用扩展色板, 避免扇区颜色重复 */
function policyColor(index: number, isDark: boolean): string {
  if (index < KUMO_CATEGORICAL_COLORS) return ChartPalette.categorical(index, isDark);
  const extras = isDark ? POLICY_EXTRA_DARK_COLORS : POLICY_EXTRA_LIGHT_COLORS;
  return extras[(index - KUMO_CATEGORICAL_COLORS) % extras.length];
}

export default function AdminOverviewPage() {
  const { t } = useTranslation();
  const { resolvedMode } = useThemeMode();
  const isDark = resolvedMode === 'dark';
  const statsQuery = useQuery({
    queryKey: ['admin', 'stats'],
    queryFn: () => adminStatsApi.get(),
  });

  const header = (
    <PageHeader title={t('nav.adminOverview')} description={t('admin.overview.description')} />
  );

  if (statsQuery.isPending) {
    return (
      <>
        {header}
        <NumberCardsSkeleton count={4} />
        <div className="mt-4 grid grid-cols-1 gap-4 md:grid-cols-2">
          <Card>
            <CardContent>
              <ChartSkeleton height={CHART_HEIGHT} />
            </CardContent>
          </Card>
          <Card>
            <CardContent>
              <ChartSkeleton height={CHART_HEIGHT} variant="donut" />
            </CardContent>
          </Card>
        </div>
      </>
    );
  }

  if (statsQuery.isError) {
    return (
      <>
        {header}
        <ErrorState
          message={statsQuery.error instanceof Error ? statsQuery.error.message : undefined}
          onRetry={() => void statsQuery.refetch()}
        />
      </>
    );
  }

  const stats = statsQuery.data;
  const cards = [
    { label: t('admin.overview.card.imageCount'), value: formatNumber(stats.image_count) },
    { label: t('admin.overview.card.usedBytes'), value: formatBytes(stats.used_bytes) },
    { label: t('admin.overview.card.userCount'), value: formatNumber(stats.user_count) },
    { label: t('admin.overview.card.todayUploads'), value: formatNumber(stats.today_uploads) },
  ];

  /** 按格式分布: 单序列柱状图 */
  const formatData = stats.by_format.map((item) => ({
    format: item.format,
    count: item.count,
  }));
  const formatLabel = t('admin.overview.byFormat.series');
  const formatOption: KumoChartOption = {
    tooltip: { trigger: 'axis' },
    legend: { bottom: 0 },
    grid: { left: 8, right: 16, top: 16, bottom: 48, containLabel: true },
    xAxis: {
      type: 'category',
      data: formatData.map((item) => item.format),
      axisTick: { show: false },
      axisLine: { show: false },
    },
    yAxis: {
      type: 'value',
      minInterval: 1,
      axisTick: { show: false },
      axisLine: { show: false },
      axisLabel: { formatter: (value: number) => formatNumber(value) },
    },
    series: [
      {
        name: formatLabel,
        type: 'bar',
        data: formatData.map((item) => item.count),
        itemStyle: { color: ChartPalette.categorical(0, isDark) },
      },
    ],
  };

  /** 按策略分布: 环形图, 每个策略一个扇区 */
  const policyOption: KumoChartOption = {
    tooltip: { trigger: 'item' },
    legend: { bottom: 0 },
    series: [
      {
        type: 'pie',
        radius: ['42%', '68%'],
        center: ['50%', '45%'],
        data: stats.by_policy.map((item, index) => ({
          name: item.policy_name,
          value: item.count,
          itemStyle: { color: policyColor(index, isDark) },
        })),
        label: { show: false },
        labelLine: { show: false },
      },
    ],
  };

  return (
    <>
      {header}
      <div className="flex flex-col gap-4">
        <div className="grid grid-cols-1 gap-4 sm:grid-cols-2 md:grid-cols-4">
          {cards.map((card) => (
            <Card key={card.label} className="h-full">
              <CardContent>
                <p className="text-muted-foreground text-sm">{card.label}</p>
                <p className="font-heading mt-1 text-2xl font-semibold">{card.value}</p>
              </CardContent>
            </Card>
          ))}
        </div>

        <div className="grid grid-cols-1 gap-4 md:grid-cols-2">
          <Card className="h-full">
            <CardContent>
              <h2 className="font-heading mb-3 text-base font-semibold">
                {t('admin.overview.byFormat.title')}
              </h2>
              {stats.by_format.length === 0 ? (
                <EmptyState title={t('admin.overview.byFormat.empty')} />
              ) : (
                <Chart
                  echarts={echartsRuntime}
                  options={formatOption}
                  height={CHART_HEIGHT}
                  isDarkMode={isDark}
                  className="w-full"
                />
              )}
            </CardContent>
          </Card>

          <Card className="h-full">
            <CardContent>
              <h2 className="font-heading mb-3 text-base font-semibold">
                {t('admin.overview.byPolicy.title')}
              </h2>
              {stats.by_policy.length === 0 ? (
                <EmptyState title={t('admin.overview.byPolicy.empty')} />
              ) : (
                <Chart
                  echarts={echartsRuntime}
                  options={policyOption}
                  height={CHART_HEIGHT}
                  isDarkMode={isDark}
                  className="w-full"
                />
              )}
            </CardContent>
          </Card>
        </div>
      </div>
    </>
  );
}
