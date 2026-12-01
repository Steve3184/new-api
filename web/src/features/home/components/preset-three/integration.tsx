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
import { useState } from 'react'
import { useTranslation } from 'react-i18next'

import { AnimateInView } from '@/components/animate-in-view'
import { Tabs, TabsList, TabsTrigger } from '@/components/ui/tabs'
import { cn } from '@/lib/utils'

import { CodePanel } from './code-panel'

type SnippetLanguage = 'curl' | 'python' | 'node'

/** A line of the snippet, and whether pointing a client here changes it. */
type SnippetLine = [text: string, change?: 'removed' | 'added']

const SNIPPET_TABS: ReadonlyArray<[SnippetLanguage, string]> = [
  ['curl', 'cURL'],
  ['python', 'Python'],
  ['node', 'Node.js'],
]

const STEPS = [
  ['Create an API key', 'Issue a scoped key from the console in seconds.'],
  [
    'Point your SDK at the gateway',
    'Swap the base URL. Your existing OpenAI, Claude, or Gemini client keeps working.',
  ],
  [
    'Ship with confidence',
    'Routing, retries, and metering apply to every request automatically.',
  ],
] as const

const CHANGE_SIGNS = { removed: '-', added: '+' } as const

/** What an existing OpenAI client looks like once it talks to the gateway. */
function buildSnippet(language: SnippetLanguage, endpoint: string) {
  const snippets: Record<SnippetLanguage, SnippetLine[]> = {
    curl: [
      ['curl https://api.openai.com/v1/chat/completions \\', 'removed'],
      [`curl ${endpoint}/chat/completions \\`, 'added'],
      ['  -H "Authorization: Bearer $API_KEY" \\'],
      ['  -H "Content-Type: application/json" \\'],
      ["  -d '{"],
      ['    "model": "gpt-6.2-sol",'],
      ['    "messages": [{"role": "user", "content": "Hello"}]'],
      ["  }'"],
    ],
    python: [
      ['import os'],
      ['from openai import OpenAI'],
      [''],
      ['client = OpenAI('],
      [`    base_url="${endpoint}",`, 'added'],
      ['    api_key=os.environ["API_KEY"],'],
      [')'],
      [''],
      ['reply = client.chat.completions.create('],
      ['    model="claude-sonnet-5-5",'],
      ['    messages=[{"role": "user", "content": "Hello"}],'],
      [')'],
    ],
    node: [
      ["import OpenAI from 'openai'"],
      [''],
      ['const client = new OpenAI({'],
      [`  baseURL: '${endpoint}',`, 'added'],
      ['  apiKey: process.env.API_KEY,'],
      ['})'],
      [''],
      ['const reply = await client.chat.completions.create({'],
      ["  model: 'gemini-4-carbon',"],
      ["  messages: [{ role: 'user', content: 'Hello' }],"],
      ['})'],
    ],
  }
  return snippets[language]
}

type IntegrationProps = {
  /** Address clients send their requests to, without a trailing slash. */
  endpoint: string
}

/** The whole integration, shown as the diff it amounts to. */
export function Integration(props: IntegrationProps) {
  const { t } = useTranslation()
  const [language, setLanguage] = useState<SnippetLanguage>('curl')
  // Each line is keyed by where it starts in the snippet.
  let offset = 0
  const lines = buildSnippet(language, props.endpoint).map(([text, change]) => {
    const line = { text, change, offset }
    offset += text.length + 1
    return line
  })
  const snippet = lines
    .filter((line) => line.change !== 'removed')
    .map((line) => line.text)
    .join('\n')

  return (
    <section className='border-t'>
      <div className='mx-auto max-w-7xl px-4 py-20 md:px-6 md:py-28'>
        <div className='grid items-start gap-12 md:pl-(--p3-gutter) lg:grid-cols-[0.8fr_1.2fr] lg:gap-20'>
          <AnimateInView>
            <h2 className='text-3xl leading-[1.08] font-semibold tracking-[-0.03em] in-data-[script=cjk]:leading-tight in-data-[script=cjk]:tracking-normal sm:text-4xl sm:break-keep'>
              <span className='block'>{t('Change one line.')}</span>
              <span className='text-foreground/55 block font-normal'>
                {t('Keep everything else.')}
              </span>
            </h2>
            <ol className='mt-10 border-t'>
              {STEPS.map(([title, description], index) => (
                <li
                  key={title}
                  className='grid grid-cols-[2.25rem_minmax(0,1fr)] border-b py-5'
                >
                  <span className='text-muted-foreground pt-0.5 font-mono text-xs'>
                    {index + 1}
                  </span>
                  <div>
                    <h3 className='text-[15px] font-semibold'>{t(title)}</h3>
                    <p className='text-muted-foreground mt-1.5 text-sm leading-relaxed'>
                      {t(description)}
                    </p>
                  </div>
                </li>
              ))}
            </ol>
          </AnimateInView>

          <AnimateInView delay={120} className='min-w-0'>
            <CodePanel
              copyValue={snippet}
              heading={
                <Tabs
                  value={language}
                  onValueChange={(value) =>
                    setLanguage(value as SnippetLanguage)
                  }
                >
                  <TabsList
                    aria-label={t('Drop-in integration')}
                    className='h-8'
                  >
                    {SNIPPET_TABS.map(([value, label]) => (
                      <TabsTrigger
                        key={value}
                        value={value}
                        className='px-3 text-xs'
                      >
                        {label}
                      </TabsTrigger>
                    ))}
                  </TabsList>
                </Tabs>
              }
            >
              <pre className='min-h-[21rem] overflow-x-auto py-4 font-mono text-[12.5px] leading-6'>
                <code className='block min-w-max'>
                  {lines.map((line) => (
                    <span
                      key={line.offset}
                      className={cn(
                        'block px-4',
                        line.change === 'added' && 'bg-success/10',
                        line.change === 'removed' &&
                          'bg-destructive/10 text-muted-foreground'
                      )}
                    >
                      <span
                        aria-hidden='true'
                        className={cn(
                          'inline-block w-5 select-none',
                          line.change === 'added' && 'text-success',
                          line.change === 'removed' && 'text-destructive'
                        )}
                      >
                        {line.change ? CHANGE_SIGNS[line.change] : ''}
                      </span>
                      {line.text}
                      {'\n'}
                    </span>
                  ))}
                </code>
              </pre>
            </CodePanel>
          </AnimateInView>
        </div>
      </div>
    </section>
  )
}
