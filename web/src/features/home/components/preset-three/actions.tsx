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
import { Link } from '@tanstack/react-router'
import { ArrowRight, BookOpen } from 'lucide-react'
import { useTranslation } from 'react-i18next'

import { Button } from '@/components/ui/button'
import { cn } from '@/lib/utils'

type PresetThreeActionsProps = {
  isAuthenticated: boolean
  docsUrl: string
  className?: string
}

/** Primary, pricing, and docs entry points shared by the hero and the close. */
export function PresetThreeActions(props: PresetThreeActionsProps) {
  const { t } = useTranslation()
  const isExternalDocs = props.docsUrl.startsWith('http')

  return (
    <div className={cn('flex flex-wrap items-center gap-2.5', props.className)}>
      <Button
        className='group bg-foreground text-background [a]:hover:bg-foreground/85 h-11 px-5 text-sm font-semibold'
        render={<Link to={props.isAuthenticated ? '/dashboard' : '/sign-up'} />}
      >
        {t(props.isAuthenticated ? 'Go to Dashboard' : 'Get Started')}
        <ArrowRight className='ml-1 size-4 transition-transform duration-200 group-hover:translate-x-0.5' />
      </Button>
      <Button
        variant='outline'
        className='h-11 px-5 text-sm font-medium'
        render={<Link to='/pricing' />}
      >
        {t('View Pricing')}
      </Button>
      <Button
        variant='ghost'
        className='text-muted-foreground h-11 px-4 text-sm font-medium'
        render={
          isExternalDocs ? (
            <a href={props.docsUrl} target='_blank' rel='noopener noreferrer' />
          ) : (
            <Link to={props.docsUrl} />
          )
        }
      >
        <BookOpen className='mr-1 size-4' />
        {t('Docs')}
      </Button>
    </div>
  )
}
