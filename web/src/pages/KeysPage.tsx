import { useState } from 'react';
import { Plus } from 'lucide-react';
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { useTranslation } from 'react-i18next';
import { keysApi } from '../api';
import type { ApiKeyCreateRequest, ApiKeyCreated, ApiKeyRecord } from '../api';
import { PageHeader } from '../components/PageHeader';
import { CopyButton } from '../components/CopyButton';
import { EmptyState, ErrorState } from '../components/States';
import { useConfirm } from '../components/ConfirmDialog';
import { DataTable } from '../components/DataTable';
import type { DataTableColumn } from '../components/DataTable';
import { Badge } from '../components/ui/badge';
import { Button } from '../components/ui/button';
import { Checkbox } from '../components/ui/checkbox';
import {
  Dialog,
  DialogContent,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from '../components/ui/dialog';
import { Input } from '../components/ui/input';
import { Label } from '../components/ui/label';
import { toast } from '../lib/toast';
import { formatDateTime } from '../utils/format';

const KEYS_QUERY_KEY = ['keys'] as const;

/** API 密钥页 (/keys): 创建 OpenAPI 密钥, 明文仅显示一次. */
export default function KeysPage() {
  const { t } = useTranslation();
  const confirm = useConfirm();
  const queryClient = useQueryClient();

  const [createOpen, setCreateOpen] = useState(false);
  const [name, setName] = useState('');
  const [nameError, setNameError] = useState<string | undefined>(undefined);
  const [uploadEnabled, setUploadEnabled] = useState(true);
  const [created, setCreated] = useState<ApiKeyCreated | null>(null);

  const listQuery = useQuery({ queryKey: KEYS_QUERY_KEY, queryFn: keysApi.list });

  const createMutation = useMutation({
    mutationFn: (body: ApiKeyCreateRequest) => keysApi.create(body),
    onSuccess: (data) => {
      setCreated(data);
      toast.success(t('account.keys.created'));
    },
  });

  const deleteMutation = useMutation({
    mutationFn: (id: number) => keysApi.remove(id),
    onSuccess: async () => {
      await queryClient.invalidateQueries({ queryKey: KEYS_QUERY_KEY });
      toast.success(t('account.keys.deleteSuccess'));
    },
  });

  const openCreateDialog = () => {
    setCreated(null);
    setName('');
    setNameError(undefined);
    setUploadEnabled(true);
    createMutation.reset();
    setCreateOpen(true);
  };

  const closeCreateDialog = () => {
    setCreateOpen(false);
    setName('');
    setNameError(undefined);
    setUploadEnabled(true);
    createMutation.reset();
    if (created) {
      setCreated(null);
      void queryClient.invalidateQueries({ queryKey: KEYS_QUERY_KEY });
    }
  };

  const handleCreate = () => {
    const trimmed = name.trim();
    if (trimmed === '') {
      setNameError(t('account.keys.nameRequired'));
      return;
    }
    setNameError(undefined);
    createMutation.mutate({ name: trimmed, upload: uploadEnabled });
  };

  const handleDelete = async (record: ApiKeyRecord) => {
    const confirmed = await confirm({
      title: t('common.confirm.deleteKey'),
      danger: true,
      confirmText: t('account.keys.delete'),
    });
    if (!confirmed) return;
    deleteMutation.mutate(record.id);
  };

  const columns: DataTableColumn<ApiKeyRecord>[] = [
    {
      id: 'name',
      header: t('account.keys.name'),
      cell: (record) => <span className="font-medium">{record.name}</span>,
    },
    {
      id: 'permissions',
      header: t('account.keys.permissions'),
      cell: (record) => (
        <div className="flex flex-wrap gap-1">
          {record.permissions.map((permission) => (
            <Badge key={permission} variant="secondary">
              {permission === 'upload'
                ? t('account.keys.uploadPermission')
                : t('account.keys.driversPermission')}
            </Badge>
          ))}
        </div>
      ),
    },
    {
      id: 'createdAt',
      header: t('account.keys.createdAt'),
      cell: (record) => formatDateTime(record.created_at),
    },
    {
      id: 'lastUsedAt',
      header: t('account.keys.lastUsedAt'),
      cell: (record) => formatDateTime(record.last_used_at),
    },
    {
      id: 'actions',
      header: '',
      align: 'right',
      cell: (record) => (
        <Button
          variant="destructive"
          size="sm"
          disabled={deleteMutation.isPending}
          onClick={() => void handleDelete(record)}
        >
          {t('account.keys.delete')}
        </Button>
      ),
    },
  ];

  const records = listQuery.data ?? [];
  const createError = createMutation.error;

  return (
    <>
      <PageHeader
        title={t('nav.keys')}
        description={t('account.keys.description')}
        actions={
          <Button onClick={openCreateDialog}>
            <Plus className="size-4" />
            {t('account.keys.create')}
          </Button>
        }
      />

      {listQuery.isError ? (
        <ErrorState onRetry={() => void listQuery.refetch()} />
      ) : (
        <DataTable
          columns={columns}
          rows={records}
          loading={listQuery.isPending}
          emptyState={
            <EmptyState
              title={t('account.keys.emptyTitle')}
              description={t('account.keys.emptyDescription')}
              action={
                <Button onClick={openCreateDialog}>
                  <Plus className="size-4" />
                  {t('account.keys.create')}
                </Button>
              }
            />
          }
        />
      )}

      <Dialog
        open={createOpen}
        onOpenChange={(open) => (open ? openCreateDialog() : closeCreateDialog())}
      >
        <DialogContent>
          <DialogHeader>
            <DialogTitle>
              {created ? t('account.keys.createdTitle') : t('account.keys.createTitle')}
            </DialogTitle>
          </DialogHeader>
          {created ? (
            <div className="space-y-3">
              <p className="text-warning text-sm">{t('account.keys.keyWarning')}</p>
              <div className="flex items-center gap-2">
                <span className="font-mono text-xs break-all">{created.key}</span>
                <CopyButton value={created.key} />
              </div>
            </div>
          ) : (
            <div className="space-y-2">
              <Label htmlFor="key-name">{t('account.keys.name')}</Label>
              <Input
                id="key-name"
                value={name}
                autoComplete="off"
                onChange={(event) => {
                  setName(event.target.value);
                  setNameError(undefined);
                }}
                onKeyDown={(event) => {
                  if (event.key === 'Enter') handleCreate();
                }}
              />
              <div className="flex items-center gap-2 pt-1">
                <Checkbox id="key-drivers" checked disabled />
                <Label htmlFor="key-drivers">{t('account.keys.driversPermission')}</Label>
              </div>
              <div className="flex items-center gap-2">
                <Checkbox
                  id="key-upload"
                  checked={uploadEnabled}
                  onCheckedChange={(checked) => setUploadEnabled(checked === true)}
                />
                <Label htmlFor="key-upload">{t('account.keys.uploadPermission')}</Label>
              </div>
              {nameError && <p className="text-destructive text-sm">{nameError}</p>}
              {createError && <p className="text-destructive text-sm">{createError.message}</p>}
            </div>
          )}
          <DialogFooter>
            {created ? (
              <Button onClick={closeCreateDialog}>{t('account.keys.done')}</Button>
            ) : (
              <>
                <Button variant="outline" onClick={closeCreateDialog}>
                  {t('common.action.cancel')}
                </Button>
                <Button disabled={createMutation.isPending} onClick={handleCreate}>
                  {createMutation.isPending
                    ? t('account.keys.creating')
                    : t('account.keys.createSubmit')}
                </Button>
              </>
            )}
          </DialogFooter>
        </DialogContent>
      </Dialog>
    </>
  );
}
