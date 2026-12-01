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
import { describe, expect, test } from 'vitest'

import { CHANNEL_TYPE_GROUP_REFERENCE } from '../../constants'
import { channelSchema } from '../../types'
import { getChannelConfigurationState } from '../channel-configuration'
import {
  CHANNEL_FORM_DEFAULT_VALUES,
  channelFormSchema,
  transformChannelToFormDefaults,
  transformFormDataToCreatePayload,
  transformFormDataToUpdatePayload,
  type ChannelFormValues,
} from '../channel-form'

function groupReferenceForm(
  overrides: Partial<ChannelFormValues> = {}
): Partial<ChannelFormValues> {
  return {
    ...CHANNEL_FORM_DEFAULT_VALUES,
    name: 'Subscription reuse',
    type: CHANNEL_TYPE_GROUP_REFERENCE,
    group: ['subscription'],
    reference_groups: ['default', 'vip'],
    ...overrides,
  }
}

function issuePaths(values: Partial<ChannelFormValues>): string[] {
  const result = channelFormSchema.safeParse(values)
  if (result.success) return []
  return result.error.issues.map((issue) => issue.path.join('.'))
}

describe('group reference channel form', () => {
  test('accepts a group reference without key or models', () => {
    expect(issuePaths(groupReferenceForm())).toEqual([])
  })

  test('requires at least one referenced group', () => {
    expect(issuePaths(groupReferenceForm({ reference_groups: [] }))).toEqual([
      'reference_groups',
    ])
  })

  test('rejects referencing a group the channel belongs to', () => {
    expect(
      issuePaths(
        groupReferenceForm({ reference_groups: ['default', 'subscription'] })
      )
    ).toEqual(['reference_groups'])
  })

  test('still requires models for an ordinary channel', () => {
    expect(
      issuePaths({
        ...CHANNEL_FORM_DEFAULT_VALUES,
        name: 'OpenAI',
        type: 1,
        key: 'sk-test',
        models: '',
      })
    ).toEqual(['models'])
  })

  test('saves the referenced groups in the channel settings', () => {
    const payload = transformFormDataToCreatePayload(
      channelFormSchema.parse(groupReferenceForm())
    )

    expect(JSON.parse(payload.channel.settings ?? '{}')).toMatchObject({
      reference_groups: ['default', 'vip'],
    })
  })

  test('keeps its own model list and model mapping', () => {
    const payload = transformFormDataToCreatePayload(
      channelFormSchema.parse(
        groupReferenceForm({
          models: 'gpt-4o,alias',
          model_mapping: '{"alias":"gpt-4o-mini"}',
        })
      )
    )

    expect(payload.channel.models).toBe('gpt-4o,alias')
    expect(payload.channel.model_mapping).toBe('{"alias":"gpt-4o-mini"}')
  })

  test('reports the connection ready without a key or models', () => {
    const values = channelFormSchema.parse(groupReferenceForm())

    expect(
      getChannelConfigurationState(values, {}, false).sections.connection
    ).toBe('ready')
  })

  test('drops the referenced groups when the type changes', () => {
    const payload = transformFormDataToUpdatePayload(
      channelFormSchema.parse(
        groupReferenceForm({
          type: 1,
          key: 'sk-test',
          models: 'gpt-4o',
          settings: JSON.stringify({ reference_groups: ['default'] }),
        })
      ),
      7
    )

    expect(JSON.parse(payload.settings ?? '{}')).not.toHaveProperty(
      'reference_groups'
    )
  })

  test('loads the referenced groups when editing', () => {
    const channel = channelSchema.parse({
      id: 7,
      name: 'Subscription reuse',
      type: CHANNEL_TYPE_GROUP_REFERENCE,
      key: '',
      status: 1,
      created_time: 1,
      test_time: 0,
      response_time: 0,
      balance_updated_time: 0,
      models: '',
      group: 'subscription',
      settings: JSON.stringify({ reference_groups: ['default', 'vip'] }),
    })

    expect(transformChannelToFormDefaults(channel).reference_groups).toEqual([
      'default',
      'vip',
    ])
  })
})
