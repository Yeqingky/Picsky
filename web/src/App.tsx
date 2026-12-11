import { forwardRef } from 'react';
import { QueryClient, QueryClientProvider } from '@tanstack/react-query';
import { Link as RouterLink, RouterProvider } from 'react-router';
import { LinkProvider } from '@cloudflare/kumo';
import { Toasty } from '@cloudflare/kumo/components/toast';
import type { LinkComponentProps } from '@cloudflare/kumo';
import 'dayjs/locale/zh-cn';
import { AppThemeProvider } from './theme/ThemeModeProvider';
import { ConfirmProvider } from './components/ConfirmDialog';
import { TooltipProvider } from './components/ui/tooltip';
import { AuthProvider } from './hooks/useAuth';
import { router } from './router';
import { ApiError as ApiErrorClass } from './api/client';
import { toastManager } from './lib/toast';

const AppLink = forwardRef<HTMLAnchorElement, LinkComponentProps>(({ href, to, ...rest }, ref) => (
  <RouterLink ref={ref} to={href ?? to ?? ''} {...rest} />
));
AppLink.displayName = 'AppLink';

const queryClient = new QueryClient({
  defaultOptions: {
    queries: {
      retry: (failureCount, error) => {
        // 认证 / 权限 / 参数类错误不重试
        if (error instanceof ApiErrorClass && error.status >= 400 && error.status < 500)
          return false;
        return failureCount < 2;
      },
      refetchOnWindowFocus: false,
      staleTime: 10_000,
    },
    mutations: { retry: false },
  },
});

export default function App() {
  return (
    <Toasty toastManager={toastManager}>
      <QueryClientProvider client={queryClient}>
        <AppThemeProvider>
          <TooltipProvider delayDuration={200}>
            <ConfirmProvider>
              <AuthProvider>
                <LinkProvider component={AppLink}>
                  <RouterProvider router={router} />
                </LinkProvider>
              </AuthProvider>
            </ConfirmProvider>
          </TooltipProvider>
        </AppThemeProvider>
      </QueryClientProvider>
    </Toasty>
  );
}
