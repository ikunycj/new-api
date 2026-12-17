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
import { Link, useNavigate } from '@tanstack/react-router'
import { ArrowRight } from 'lucide-react'
import { useTranslation } from 'react-i18next'

import { Button } from '@/components/ui/button'
import { useMediaQuery } from '@/hooks/use-media-query'
import { useIsSidebarModuleVisible } from '@/hooks/use-sidebar-config'
import { useTopNavLinks } from '@/hooks/use-top-nav-links'
import { useOnboardingStore } from '@/stores/onboarding-store'

import { TourTip } from './tour-tip'

type IntroTourProps = {
  firstStep: boolean
  playground: boolean
  busy: boolean
  start: () => void
  finish: () => void
}

export default function IntroTour(props: IntroTourProps) {
  const { t } = useTranslation()
  const showPlayground = useIsSidebarModuleVisible('/playground')
  const showKeys = useIsSidebarModuleVisible('/keys')
  const topNavVisible = useMediaQuery('(min-width: 64rem)')
  const links = useTopNavLinks()
  const showPricing =
    topNavVisible && links.some((link) => link.href === '/pricing')
  const { progress, advance } = useOnboardingStore()
  const navigate = useNavigate()
  const stage = props.playground ? 'navigate' : progress?.overview
  if (props.firstStep || stage === 'usage') {
    return (
      <TourTip
        step={1}
        target='[data-tour="usage"]'
        busy={props.busy}
        title={t('Usage at a glance')}
        description={t(
          'See how much you spent today, how many tokens you used and how many requests you made.'
        )}
        next={props.start}
        onSkip={props.finish}
      />
    )
  }
  const toPlayground = !props.playground && showPlayground
  function showMenu() {
    if (!toPlayground && !showKeys) return props.finish()
    advance({ overview: 'navigate' })
  }
  if (stage === 'health') {
    return (
      <TourTip
        step={2}
        target='[data-tour="health"]'
        busy={props.busy}
        title={t('Performance health')}
        description={t(
          'Compare request latency across groups. Switch the time range to check stability.'
        )}
        previous={() => advance({ overview: 'usage' })}
        next={showPricing ? () => advance({ overview: 'pricing' }) : showMenu}
        onSkip={props.finish}
      />
    )
  }
  if (stage === 'pricing' && showPricing) {
    return (
      <TourTip
        step={3}
        target='[data-tour="pricing"]'
        busy={props.busy}
        title={t('Model Square')}
        description={t(
          'Compare model capabilities and prices here. Copy a model name to use in your app.'
        )}
        previous={() => advance({ overview: 'health' })}
        next={showMenu}
        onSkip={props.finish}
      />
    )
  }
  function previous() {
    if (props.playground) {
      advance({ overview: 'navigate' })
      void navigate({
        to: '/dashboard/$section',
        params: { section: 'overview' },
      })
    } else {
      advance({ overview: showPricing ? 'pricing' : 'health' })
    }
  }

  if (props.playground && !showKeys) {
    return (
      <TourTip
        step={4}
        target='[data-sidebar="menu-button"][href="/playground"]'
        busy={props.busy}
        title={t('Playground')}
        description={t(
          'Open the Playground to try a model in your browser without an API key.'
        )}
        previous={previous}
        next={props.finish}
        onSkip={props.finish}
      />
    )
  }
  const destination = toPlayground ? '/playground' : '/keys'
  return (
    <TourTip
      step={toPlayground ? 4 : 5}
      target={`[data-sidebar="menu-button"][href="${destination}"]`}
      busy={props.busy}
      title={toPlayground ? t('Playground') : t('API Keys')}
      description={
        toPlayground
          ? t(
              'Open the Playground to try a model in your browser without an API key.'
            )
          : t(
              'An API key lets an app use AI models on your account. Keep it private so others cannot spend your balance.'
            )
      }
      previous={previous}
      onSkip={props.finish}
      action={
        <Button render={<Link to={destination} />} disabled={props.busy}>
          {toPlayground ? t('Open Playground') : t('Go to API Keys')}
          <ArrowRight data-icon='inline-end' aria-hidden='true' />
        </Button>
      }
    />
  )
}
