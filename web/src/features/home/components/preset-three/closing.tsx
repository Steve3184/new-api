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
import { useTranslation } from 'react-i18next'

import { AnimateInView } from '@/components/animate-in-view'

import { PresetThreeActions } from './actions'

type ClosingProps = {
  isAuthenticated: boolean
  docsUrl: string
}

/** The last call to start, set as large as the opening line. */
export function Closing(props: ClosingProps) {
  const { t } = useTranslation()

  return (
    <section className='border-t'>
      <div className='mx-auto max-w-7xl px-4 py-24 md:px-6 md:py-32'>
        <AnimateInView className='md:pl-(--p3-gutter)'>
          <h2 className='max-w-4xl text-4xl leading-[1.05] font-semibold tracking-[-0.035em] in-data-[script=cjk]:leading-tight in-data-[script=cjk]:tracking-normal sm:text-6xl sm:break-keep'>
            <span className='block'>{t('Your models. Your rules.')}</span>
            <span className='text-foreground/55 block font-normal'>
              {t('One gateway.')}
            </span>
          </h2>
          <p className='text-muted-foreground mt-6 max-w-xl text-base leading-relaxed md:text-lg'>
            {t(
              'Sign up, create a key, and make your first request in minutes, with every model behind the same endpoint.'
            )}
          </p>
          <PresetThreeActions
            className='mt-9'
            isAuthenticated={props.isAuthenticated}
            docsUrl={props.docsUrl}
          />
        </AnimateInView>
      </div>
    </section>
  )
}
