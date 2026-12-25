/*
Copyright (C) 2023-2026 QuantumNous

This program is free software: you can redistribute it and/or modify
it under the terms of the GNU Affero General Public License as
published by the Free Software Foundation, either version 3 of the
License, or (at your option) any later version.

This program is distributed in the hope that it will be useful,
but WITHOUT ANY WARRANTY; without even the implied warranty of
MERCHANTABILITY or FITNESS FOR A PARTICULAR PURPOSE. See the
GNU Affero General Public License for more details.

You should have received a copy of the GNU Affero General Public License
along with this program. If not, see <https://www.gnu.org/licenses/>.

For commercial licensing, please contact support@quantumnous.com
*/
import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import {
  createMemoryHistory,
  createRouter,
  RouterProvider,
} from '@tanstack/react-router'
import { renderToString } from 'react-dom/server'

import { FontProvider } from './context/font-provider'
import { PRERENDER_SERVER_ADDRESS } from './features/docs/hooks/use-docs-base-url'
import i18n, { i18nReady } from './i18n/config'
import {
  initializePublicBootstrap,
  setPrerenderBootstrap,
  type PublicBootstrap,
} from './lib/public-bootstrap'
import { routeTree } from './routeTree.gen'

const PRERENDER_STATUS = {
  HeaderNavModules: '',
  customer_service: '',
  footer_html: '',
  logo: '__NEW_API_LOGO__',
  server_address: PRERENDER_SERVER_ADDRESS,
  system_name: '__NEW_API_SYSTEM_NAME__',
}

export async function renderHome(locale: string): Promise<string> {
  await i18nReady
  await i18n.changeLanguage(locale)

  const bootstrap: PublicBootstrap = {
    home_page_content: '',
    home_page_content_loaded: true,
    locale,
    setup: true,
    status: PRERENDER_STATUS,
  }
  setPrerenderBootstrap(bootstrap)
  initializePublicBootstrap()

  const queryClient = new QueryClient({
    defaultOptions: {
      queries: {
        refetchOnWindowFocus: false,
        retry: false,
        staleTime: 5 * 60 * 1000,
      },
    },
  })
  queryClient.setQueryData(['status'], PRERENDER_STATUS)

  const router = createRouter({
    routeTree,
    context: { queryClient },
    history: createMemoryHistory({ initialEntries: ['/'] }),
    isServer: true,
    defaultPreload: 'intent',
    defaultPreloadStaleTime: 0,
  })
  try {
    await router.load()
    initializePublicBootstrap()

    return renderToString(
      <QueryClientProvider client={queryClient}>
        <FontProvider>
          <RouterProvider router={router} />
        </FontProvider>
      </QueryClientProvider>
    )
  } finally {
    // Each locale owns its query cache. Release its timers after rendering.
    queryClient.clear()
  }
}
