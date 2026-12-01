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
import { useReducedMotion } from 'motion/react'
import { useEffect, useState } from 'react'
import { useTranslation } from 'react-i18next'

import { PublicLayout } from '@/components/layout'
import { Footer } from '@/components/layout/components/footer'
import { useStatus } from '@/hooks/use-status'
import { useSystemConfig } from '@/hooks/use-system-config'
import { useAuthStore } from '@/stores/auth-store'

import { AI_MODELS } from '../../constants'
import { type CatalogVendor, usePlatformStats } from '../../hooks'
import { AgentSetup } from './agent-setup'
import { Closing } from './closing'
import { Datasheet } from './datasheet'
import { PresetThreeHero } from './hero'
import { Integration } from './integration'
import { CatalogHeading, LineCatalog } from './line-catalog'
import { MAX_LINES } from './lines'

// How long the entrance takes to bring the request down to the endpoint.
const ARRIVAL_MS = 850

/**
 * Homepage built to stay smooth on slow devices: it follows the site theme
 * and draws its one figure, a line diagram of the gateway, with plain boxes
 * that only ever animate on the compositor.
 */
export function PresetThree() {
  const { i18n } = useTranslation()
  const { status } = useStatus()
  const { homepage } = useSystemConfig()
  const isAuthenticated = useAuthStore((state) => !!state.auth.user)
  const platform = usePlatformStats(true)
  const reducedMotion = useReducedMotion() ?? false
  // No line leaves the endpoint before the request has reached it.
  const [arrived, setArrived] = useState(false)
  useEffect(() => {
    const timer = window.setTimeout(
      () => setArrived(true),
      reducedMotion ? 0 : ARRIVAL_MS
    )
    return () => window.clearTimeout(timer)
  }, [reducedMotion])
  const charted = platform.settled && arrived
  const docsUrl =
    (status?.docs_link as string | undefined) || 'https://docs.newapi.pro'
  const configuredServerAddress =
    typeof status?.server_address === 'string'
      ? status.server_address.trim().replace(/\/+$/, '')
      : ''
  const origin = configuredServerAddress || globalThis.location.origin
  const endpoint = `${origin}/v1`
  const script = /^(zh|ja)/i.test(i18n.resolvedLanguage || i18n.language)
    ? 'cjk'
    : 'latin'

  // Without a catalog to read, the lines stand for the providers the gateway
  // is commonly put in front of.
  let lines: CatalogVendor[] = platform.catalog.slice(0, MAX_LINES)
  if (!charted) {
    lines = []
  } else if (lines.length === 0) {
    lines = AI_MODELS.map((icon) => ({
      name: icon.split('.')[0],
      icon,
      configured: false,
      models: [],
    }))
  }

  return (
    <PublicLayout showMainContainer={false}>
      <div data-script={script} className='preset-three font-public-sans'>
        <main>
          <PresetThreeHero
            titleMode={homepage.presetTitleMode}
            isAuthenticated={isAuthenticated}
            docsUrl={docsUrl}
            slaText={homepage.presetSlaEnabled ? homepage.presetSlaText : ''}
            endpoint={endpoint}
            lineCount={lines.length}
          >
            <CatalogHeading platform={platform} />
          </PresetThreeHero>
          <LineCatalog
            lines={lines}
            remaining={platform.catalog.length - lines.length}
            pending={!charted}
            browsable={platform.catalog.length > 0}
          />
          <AgentSetup origin={origin} isAuthenticated={isAuthenticated} />
          <Integration endpoint={endpoint} />
          <Datasheet />
          <Closing isAuthenticated={isAuthenticated} docsUrl={docsUrl} />
        </main>
        <Footer />
      </div>
    </PublicLayout>
  )
}
