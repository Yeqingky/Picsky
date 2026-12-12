import { useCallback, useEffect, useMemo, useState } from 'react';
import { Outlet, useLocation, useNavigate } from 'react-router';
import {
  CloudArrowUpIcon,
  ClockCounterClockwiseIcon,
  GaugeIcon,
  GearSixIcon,
  HardDriveIcon,
  ImagesIcon,
  KeyIcon,
  ShieldCheckIcon,
  SignOutIcon,
  SquaresFourIcon,
  UserIcon,
  UsersIcon,
  UsersThreeIcon,
  WrenchIcon,
} from '@phosphor-icons/react';
import type { Icon } from '@phosphor-icons/react';
import { useTranslation } from 'react-i18next';
import { DropdownMenu } from '@cloudflare/kumo/components/dropdown';
import { Sidebar, useSidebar } from '@cloudflare/kumo/components/sidebar';
import { cn } from '../lib/utils';
import { useAuth } from '../hooks/useAuth';
import { useReferrerPolicy, useSiteInfo, useSiteName } from '../hooks/useSite';
import { cravatarAvatarUrl } from '../utils/avatar';
import { isAdminVisible, hasPermission } from '../utils/permissions';
import type { PermissionName } from '../api/types';
import { ThemeModeToggleButton } from '../components/ThemeModeToggleButton';
import {
  CompressionSettingsButton,
  UploadSettingsButton,
} from '../components/upload/UploadSettingsSheets';

interface NavItem {
  key: string;
  labelKey: string;
  path: string;
  icon: Icon;
  permission?: PermissionName;
  children?: NavItem[];
}

function buildNavItems(permissions: readonly string[], apiKeysEnabled: boolean): NavItem[] {
  const items: NavItem[] = [
    { key: 'dashboard', labelKey: 'nav.dashboard', path: '/', icon: GaugeIcon },
    { key: 'upload', labelKey: 'nav.upload', path: '/upload', icon: CloudArrowUpIcon },
    { key: 'gallery', labelKey: 'nav.gallery', path: '/gallery', icon: ImagesIcon },
  ];
  if (apiKeysEnabled) {
    items.push({ key: 'keys', labelKey: 'nav.keys', path: '/keys', icon: KeyIcon });
  }
  items.push({ key: 'profile', labelKey: 'nav.profile', path: '/profile', icon: UserIcon });

  if (!isAdminVisible(permissions)) return items;

  const adminChildrenAll: NavItem[] = [
    {
      key: 'admin-overview',
      labelKey: 'nav.adminOverview',
      path: '/admin',
      icon: SquaresFourIcon,
    },
    {
      key: 'admin-users',
      labelKey: 'nav.adminUsers',
      path: '/admin/users',
      icon: UsersThreeIcon,
      permission: 'manage_users',
    },
    {
      key: 'admin-groups',
      labelKey: 'nav.adminGroups',
      path: '/admin/groups',
      icon: UsersIcon,
      permission: 'manage_groups',
    },
    {
      key: 'admin-policies',
      labelKey: 'nav.adminPolicies',
      path: '/admin/policies',
      icon: HardDriveIcon,
      permission: 'manage_policies',
    },
    {
      key: 'admin-settings',
      labelKey: 'nav.adminSettings',
      path: '/admin/settings',
      icon: GearSixIcon,
      permission: 'manage_settings',
    },
    {
      key: 'admin-tasks',
      labelKey: 'nav.adminTasks',
      path: '/admin/tasks',
      icon: WrenchIcon,
      permission: 'manage_settings',
    },
    {
      key: 'admin-logs',
      labelKey: 'nav.adminLogs',
      path: '/admin/logs',
      icon: ClockCounterClockwiseIcon,
      permission: 'view_logs',
    },
  ];
  const adminChildren = adminChildrenAll.filter(
    (item) => !item.permission || hasPermission(permissions, item.permission),
  );

  items.push({
    key: 'admin',
    labelKey: 'nav.admin',
    path: '/admin',
    icon: ShieldCheckIcon,
    children: adminChildren,
  });

  return items;
}

function SidebarBrand() {
  const { state, isMobile } = useSidebar();
  const siteName = useSiteName();
  const expanded = isMobile || state !== 'collapsed';

  return (
    <div className="flex min-w-0 items-center gap-2.5">
      <img src="/logo.svg" alt={siteName} className="size-7 shrink-0" />
      {expanded && (
        <span className="font-heading truncate text-base font-bold text-kumo-default">
          {siteName}
        </span>
      )}
    </div>
  );
}

function NavList() {
  const { t } = useTranslation();
  const { permissions } = useAuth();
  const { data: siteInfo } = useSiteInfo();
  const { state, isMobile, setOpenMobile } = useSidebar();
  const location = useLocation();
  const apiKeysEnabled = siteInfo?.api_keys_enabled === true;
  const navItems = useMemo(
    () => buildNavItems(permissions, apiKeysEnabled),
    [permissions, apiKeysEnabled],
  );
  const adminItem = navItems.find((item) => item.children);
  const adminSelected = adminItem
    ? adminItem.children!.some((child) => location.pathname === child.path)
    : false;
  const [adminOpen, setAdminOpen] = useState(adminSelected);

  useEffect(() => {
    if (adminSelected) setAdminOpen(true);
  }, [adminSelected]);

  const closeMobile = useCallback(() => {
    if (isMobile) setOpenMobile(false);
  }, [isMobile, setOpenMobile]);

  return (
    <Sidebar.Group>
      <Sidebar.Menu>
        {navItems.map((item) => {
          if (!item.children) {
            return (
              <Sidebar.MenuButton
                key={item.key}
                icon={item.icon}
                href={item.path}
                active={location.pathname === item.path}
                tooltip={t(item.labelKey)}
                onClick={closeMobile}
              >
                {t(item.labelKey)}
              </Sidebar.MenuButton>
            );
          }

          const parentActive = adminSelected && (state === 'collapsed' || isMobile);

          return (
            <Sidebar.MenuItem key={item.key}>
              <Sidebar.Collapsible open={adminOpen} onOpenChange={setAdminOpen}>
                <Sidebar.CollapsibleTrigger
                  render={
                    <Sidebar.MenuButton
                      icon={item.icon}
                      active={parentActive}
                      tooltip={t(item.labelKey)}
                    >
                      {t(item.labelKey)}
                      <Sidebar.MenuChevron />
                    </Sidebar.MenuButton>
                  }
                />
                <Sidebar.CollapsibleContent>
                  <Sidebar.MenuSub>
                    {item.children.map((child) => (
                      <Sidebar.MenuSubButton
                        key={child.key}
                        href={child.path}
                        active={location.pathname === child.path}
                        onClick={closeMobile}
                      >
                        {t(child.labelKey)}
                      </Sidebar.MenuSubButton>
                    ))}
                  </Sidebar.MenuSub>
                </Sidebar.CollapsibleContent>
              </Sidebar.Collapsible>
            </Sidebar.MenuItem>
          );
        })}
      </Sidebar.Menu>
    </Sidebar.Group>
  );
}

function SidebarNavTrigger() {
  const { t } = useTranslation();
  const { isMobile, open, openMobile } = useSidebar();
  const expanded = isMobile ? openMobile : open;

  return (
    <Sidebar.Trigger
      aria-label={expanded ? t('common.a11y.closeMenu') : t('common.a11y.openMenu')}
    />
  );
}

function UserAvatar({ src, fallback }: { src: string; fallback: string }) {
  const referrerPolicy = useReferrerPolicy(src);
  const [failed, setFailed] = useState(false);
  const [loaded, setLoaded] = useState(false);

  return (
    <span className="relative flex size-8 shrink-0 items-center justify-center overflow-hidden rounded-full bg-kumo-tint text-xs font-medium text-kumo-default select-none">
      <span className={cn(src && !failed && 'opacity-0')}>{fallback}</span>
      {src && !failed ? (
        <img
          src={src}
          alt=""
          referrerPolicy={referrerPolicy}
          className={cn(
            'absolute inset-0 size-full object-cover transition-opacity',
            loaded ? 'opacity-100' : 'opacity-0',
          )}
          onLoad={() => setLoaded(true)}
          onError={() => setFailed(true)}
        />
      ) : null}
    </span>
  );
}

function UserMenu() {
  const { t } = useTranslation();
  const { user, logout } = useAuth();
  const navigate = useNavigate();
  const avatarUrl = user?.avatar_url || cravatarAvatarUrl(user?.email) || '';
  const fallback = (user?.nickname || user?.username || '?').slice(0, 1).toUpperCase();

  const handleLogout = async () => {
    await logout();
    navigate('/login', { replace: true });
  };

  return (
    <DropdownMenu>
      <DropdownMenu.Trigger
        render={
          <button
            type="button"
            aria-label={t('nav.userMenu')}
            className="rounded-full p-0.5 transition-colors hover:bg-kumo-tint"
          >
            <UserAvatar key={avatarUrl} src={avatarUrl} fallback={fallback} />
          </button>
        }
      />
      <DropdownMenu.Content align="end" className="w-52">
        <DropdownMenu.Item icon={UserIcon} onClick={() => navigate('/profile')}>
          {t('nav.profile')}
        </DropdownMenu.Item>
        <DropdownMenu.Separator />
        <DropdownMenu.Item variant="danger" icon={SignOutIcon} onClick={() => void handleLogout()}>
          {t('common.action.logout')}
        </DropdownMenu.Item>
      </DropdownMenu.Content>
    </DropdownMenu>
  );
}

export function AppLayout() {
  const { permissions } = useAuth();
  const { pathname } = useLocation();

  return (
    <Sidebar.Provider
      className="app-shell h-svh overflow-hidden bg-kumo-canvas text-kumo-default"
      peekable
    >
      <Sidebar>
        <Sidebar.Header>
          <SidebarBrand />
        </Sidebar.Header>
        <Sidebar.Content>
          <NavList />
        </Sidebar.Content>
        <Sidebar.Footer>
          <SidebarNavTrigger />
        </Sidebar.Footer>
      </Sidebar>

      <div className="flex h-svh min-h-0 min-w-0 flex-1 flex-col">
        <header className="sticky top-0 z-30 flex h-[58px] shrink-0 items-center gap-2 border-b border-kumo-line bg-kumo-base/80 px-4 backdrop-blur md:px-6">
          <div className="md:hidden">
            <SidebarNavTrigger />
          </div>
          <div className="flex-1" />
          {pathname === '/upload' && hasPermission(permissions, 'upload') && (
            <>
              <CompressionSettingsButton />
              <UploadSettingsButton />
            </>
          )}
          <ThemeModeToggleButton />
          <UserMenu />
        </header>

        <main className="mx-auto flex min-h-0 w-full max-w-[1600px] flex-1 flex-col overflow-y-auto px-4 pt-4 pb-16 md:px-6 md:pt-6 md:pb-16">
          <Outlet />
        </main>
      </div>
    </Sidebar.Provider>
  );
}
