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
import { ArrowRight } from 'lucide-react'
import { useInView } from 'motion/react'
import { useMemo, useRef, useState } from 'react'
import { useTranslation } from 'react-i18next'

import { AnimateInView } from '@/components/animate-in-view'
import { CopyButton } from '@/components/copy-button'
import { Tabs, TabsContent, TabsList, TabsTrigger } from '@/components/ui/tabs'
import { getLobeIcon } from '@/lib/lobe-icon'

import { type AgentGuide, buildAgentGuides } from './agents'
import { CodePanel } from './code-panel'

const PATH_CLASS = 'text-muted-foreground min-w-0 truncate font-mono text-xs'

type AgentSetupProps = {
  /** Address of the gateway, without a path or a trailing slash. */
  origin: string
  isAuthenticated: boolean
}

function AgentGuidePanel(props: AgentSetupProps & { guide: AgentGuide }) {
  const { t } = useTranslation()
  const screen = props.guide.screen
  // What the visitor types into a field that has no fixed value.
  const standIns = {
    address: `${props.origin}/v1`,
    key: t('Your API key'),
    model: t('Any model ID from the catalog'),
  }

  return (
    <div className='grid h-full grid-rows-[1fr_auto] gap-8 lg:grid-cols-[1.25fr_0.75fr] lg:grid-rows-1 lg:gap-12'>
      {/* The last block takes up the slack, so every agent fills the same
          frame however little it needs. */}
      <div className='flex min-w-0 flex-col gap-4 *:last:flex-1'>
        {props.guide.files?.map((file) => (
          <CodePanel
            key={file.path}
            heading={<code className={PATH_CLASS}>{file.path}</code>}
            copyValue={file.code}
          >
            <pre className='overflow-x-auto px-4 py-4 font-mono text-[12.5px] leading-6'>
              <code>{file.code}</code>
            </pre>
          </CodePanel>
        ))}
        {screen && (
          <CodePanel
            heading={<span className={PATH_CLASS}>{screen.path}</span>}
          >
            <dl className='divide-y border-b font-mono text-[12.5px]'>
              {screen.fields.map((field) => (
                <div
                  key={field.label}
                  className='grid min-h-12 grid-cols-[minmax(0,1fr)_2rem] items-center gap-x-3 px-4 py-2 sm:grid-cols-[15rem_minmax(0,1fr)_2rem]'
                >
                  <dt className='text-muted-foreground col-start-1'>
                    {field.label}
                  </dt>
                  <dd className='col-start-1 min-w-0 truncate sm:col-start-2'>
                    {typeof field.value === 'string'
                      ? field.value
                      : standIns[field.value.stands]}
                  </dd>
                  {typeof field.value !== 'string' &&
                    field.value.stands === 'address' && (
                      <CopyButton
                        value={standIns.address}
                        className='text-muted-foreground col-start-2 row-span-2 row-start-1 size-8 sm:col-start-3 sm:row-span-1'
                        iconClassName='size-3.5'
                      />
                    )}
                </div>
              ))}
            </dl>
          </CodePanel>
        )}
      </div>
      <div className='text-muted-foreground space-y-3 text-sm leading-relaxed'>
        {props.guide.notes.map((note) => (
          <p key={note}>{t(note)}</p>
        ))}
        {props.guide.prefilled && (
          <p>
            {t(
              'The API keys page can write these files for you, with your key and model filled in.'
            )}
          </p>
        )}
        <Link
          to={props.isAuthenticated ? '/keys' : '/sign-up'}
          className='group text-foreground hover:text-foreground/70 inline-flex items-center gap-1.5 pt-2 font-medium transition-colors'
        >
          {t('Create an API key')}
          <ArrowRight className='size-4 transition-transform duration-200 group-hover:translate-x-0.5' />
        </Link>
      </div>
    </div>
  )
}

/**
 * The agents side of the diagram: one neutral line with a stop per coding
 * agent. The page tours the stops by itself, showing what each agent needs
 * to reach the gateway, until the visitor picks one.
 */
export function AgentSetup(props: AgentSetupProps) {
  const { t } = useTranslation()
  const guides = useMemo(() => buildAgentGuides(props.origin), [props.origin])
  const ref = useRef<HTMLDivElement>(null)
  const inView = useInView(ref, { amount: 0.4 })
  const [shown, setShown] = useState(guides[0].id)
  // The tour ends for good the moment the visitor takes over.
  const [touring, setTouring] = useState(true)
  const [hovering, setHovering] = useState(false)

  return (
    <section className='border-t'>
      <div className='mx-auto max-w-7xl px-4 py-20 md:px-6 md:py-28'>
        <div className='md:pl-(--p3-gutter)'>
          <AnimateInView>
            <h2 className='text-3xl leading-[1.08] font-semibold tracking-[-0.03em] in-data-[script=cjk]:leading-tight in-data-[script=cjk]:tracking-normal sm:text-4xl sm:break-keep'>
              <span className='block'>
                {t('Works with your coding agent.')}
              </span>
              <span className='text-foreground/55 block font-normal'>
                {t('Set a base URL and a key.')}
              </span>
            </h2>
            <p className='text-muted-foreground mt-5 max-w-2xl text-base leading-relaxed'>
              {t(
                'Claude Code, Codex, and Gemini CLI connect over their own protocols. Any agent that accepts an OpenAI-compatible endpoint works the same way.'
              )}
            </p>
          </AnimateInView>

          <AnimateInView delay={100}>
            <div
              ref={ref}
              data-paused={hovering || !inView}
              onPointerEnter={() => setHovering(true)}
              onPointerLeave={() => setHovering(false)}
            >
              <Tabs
                value={shown}
                onValueChange={(value) => {
                  setShown(String(value))
                  setTouring(false)
                }}
                className='mt-12 gap-0'
              >
                <TabsList
                  variant='line'
                  aria-label={t('Supported agents')}
                  className='grid w-full grid-cols-4 items-start gap-0 p-0 group-data-horizontal/tabs:h-auto md:grid-cols-8'
                >
                  {guides.map((guide, index) => (
                    <TabsTrigger
                      key={guide.id}
                      value={guide.id}
                      className='group/stop text-muted-foreground data-active:text-foreground dark:data-active:text-foreground h-auto flex-col items-start justify-start gap-2.5 px-0 pt-0 pb-5 text-left text-xs whitespace-normal after:hidden md:text-[13px]'
                    >
                      <span
                        aria-hidden='true'
                        className='bg-foreground/20 absolute inset-x-0 top-[4px] h-(--p3-track)'
                      />
                      {touring && guide.id === shown && (
                        <span
                          aria-hidden='true'
                          className='p3-tour bg-foreground absolute inset-x-0 top-[4px] h-(--p3-track)'
                          onAnimationEnd={() =>
                            setShown(guides[(index + 1) % guides.length].id)
                          }
                        />
                      )}
                      <span
                        aria-hidden='true'
                        className='bg-background border-foreground/40 group-hover/stop:border-foreground in-data-active:border-foreground in-data-active:bg-foreground relative block size-[calc(var(--p3-track)_+_8px)] rounded-full border-[length:var(--p3-track)] transition-colors duration-200'
                      />
                      <span className='flex flex-col items-start gap-1.5 md:flex-row md:items-center'>
                        <span
                          aria-hidden='true'
                          className='flex size-4 shrink-0 items-center justify-center'
                        >
                          {getLobeIcon(guide.icon, 16)}
                        </span>
                        {guide.name}
                      </span>
                    </TabsTrigger>
                  ))}
                </TabsList>

                {/* Every guide is laid out in the same cell and only the one
                    on show is visible, so the block is as tall as the
                    longest guide and the page holds still while they change.
                    Reaching into a guide ends the tour, like picking one. */}
                <div
                  className='mt-6 grid'
                  onPointerDown={() => setTouring(false)}
                  onFocus={() => setTouring(false)}
                >
                  {guides.map((guide) =>
                    guide.id === shown ? (
                      <TabsContent
                        key={guide.id}
                        value={guide.id}
                        className='[grid-area:1/1]'
                      >
                        <AgentGuidePanel {...props} guide={guide} />
                      </TabsContent>
                    ) : (
                      <div
                        key={guide.id}
                        aria-hidden='true'
                        inert
                        className='invisible text-sm [grid-area:1/1]'
                      >
                        <AgentGuidePanel {...props} guide={guide} />
                      </div>
                    )
                  )}
                </div>
              </Tabs>
            </div>
          </AnimateInView>
        </div>
      </div>
    </section>
  )
}
