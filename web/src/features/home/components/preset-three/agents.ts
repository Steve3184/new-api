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
/** Stand-in for the visitor's key in every file they copy. */
const KEY_PLACEHOLDER = 'YOUR_API_KEY'

type AgentField = {
  /** Label of the setting as the agent's own interface shows it. */
  label: string
  /** A fixed value, the gateway address, or a stand-in the page words. */
  value: string | { stands: 'address' | 'key' | 'model' }
}

export type AgentGuide = {
  id: string
  name: string
  /** Lobe icon name. */
  icon: string
  /** Files to write, for agents that are set up through config files. */
  files?: Array<{ path: string; code: string }>
  /** Where to click and what to enter, for agents set up in their own UI. */
  screen?: { path: string; fields: AgentField[] }
  /** What to watch for, as i18n keys. */
  notes: string[]
  /** Whether the API keys page writes these files with the key filled in. */
  prefilled?: boolean
}

const OPENAI_COMPATIBLE_EXTENSION: Pick<AgentGuide, 'screen' | 'notes'> = {
  screen: {
    path: 'Settings',
    fields: [
      { label: 'API Provider', value: 'OpenAI Compatible' },
      { label: 'Base URL', value: { stands: 'address' } },
      { label: 'API Key', value: { stands: 'key' } },
      { label: 'Model', value: { stands: 'model' } },
    ],
  },
  notes: [
    'Open the extension settings and choose OpenAI Compatible as the API provider.',
  ],
}

/**
 * How each supported coding agent is pointed at the gateway. Claude Code and
 * Gemini CLI speak their own protocols at the bare address; everything that
 * speaks OpenAI's goes to /v1. The files hold only what the connection needs:
 * the API keys page writes the complete ones.
 */
export function buildAgentGuides(origin: string): AgentGuide[] {
  return [
    {
      id: 'claude-code',
      name: 'Claude Code',
      icon: 'ClaudeCode',
      files: [
        {
          path: '~/.claude/settings.json',
          code: JSON.stringify(
            {
              env: {
                ANTHROPIC_BASE_URL: `${origin}/`,
                ANTHROPIC_AUTH_TOKEN: KEY_PLACEHOLDER,
              },
            },
            null,
            2
          ),
        },
      ],
      notes: [
        'Merge this object into settings.json. The Anthropic-format base URL must end with / and must not include /v1.',
      ],
      prefilled: true,
    },
    {
      id: 'codex',
      name: 'Codex',
      icon: 'Codex',
      files: [
        {
          path: '~/.codex/config.toml',
          code: [
            'model_provider = "OpenAI"',
            '',
            '[model_providers.OpenAI]',
            'name = "OpenAI"',
            `base_url = "${origin}/v1"`,
            'wire_api = "responses"',
            'requires_openai_auth = true',
          ].join('\n'),
        },
        {
          path: '~/.codex/auth.json',
          code: JSON.stringify({ OPENAI_API_KEY: KEY_PLACEHOLDER }, null, 2),
        },
      ],
      notes: [
        'Place this content at the beginning of config.toml. Merge it carefully if the file already contains these sections.',
        'Create auth.json if it does not exist and keep it private.',
      ],
      prefilled: true,
    },
    {
      id: 'gemini-cli',
      name: 'Gemini CLI',
      icon: 'GeminiCLI',
      files: [
        {
          path: '~/.gemini/.env',
          code: [
            `GOOGLE_GEMINI_BASE_URL=${origin}`,
            `GEMINI_API_KEY=${KEY_PLACEHOLDER}`,
          ].join('\n'),
        },
      ],
      notes: [
        'Gemini CLI reads these values at startup, so relaunch it after saving.',
      ],
    },
    {
      id: 'opencode',
      name: 'OpenCode',
      icon: 'OpenCode',
      files: [
        {
          path: '~/.config/opencode/opencode.json',
          code: JSON.stringify(
            {
              $schema: 'https://opencode.ai/config.json',
              provider: {
                openai: {
                  options: {
                    baseURL: `${origin}/v1`,
                    apiKey: KEY_PLACEHOLDER,
                  },
                },
              },
            },
            null,
            2
          ),
        },
      ],
      notes: [
        'Create the config file if needed. You may store the API key here or configure credentials with the /connect command.',
      ],
      prefilled: true,
    },
    {
      id: 'cursor',
      name: 'Cursor',
      icon: 'Cursor',
      screen: {
        path: 'Cursor Settings → Models → API Keys',
        fields: [
          { label: 'OpenAI API Key', value: { stands: 'key' } },
          { label: 'Override OpenAI Base URL', value: { stands: 'address' } },
        ],
      },
      notes: [
        'Open Cursor Settings, then Models, then API Keys, and add each model by its ID. The custom address applies to Chat and Agent; Tab keeps using Cursor models.',
      ],
    },
    {
      id: 'cline',
      name: 'Cline',
      icon: 'Cline',
      ...OPENAI_COMPATIBLE_EXTENSION,
    },
    {
      id: 'roo-code',
      name: 'Roo Code',
      icon: 'RooCode',
      ...OPENAI_COMPATIBLE_EXTENSION,
    },
    {
      id: 'kilo-code',
      name: 'Kilo Code',
      icon: 'KiloCode',
      screen: {
        path: 'Settings → Providers → Custom provider',
        fields: [
          { label: 'Provider API', value: 'OpenAI Compatible' },
          { label: 'Base URL', value: { stands: 'address' } },
          { label: 'API key', value: { stands: 'key' } },
          { label: 'Models', value: { stands: 'model' } },
        ],
      },
      notes: ['Open Settings, then Providers, and add a custom provider.'],
    },
  ]
}
