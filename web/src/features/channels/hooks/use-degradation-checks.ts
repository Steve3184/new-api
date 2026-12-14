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
import { useCallback, useEffect, useRef, useState } from 'react'
import { useTranslation } from 'react-i18next'

import type {
  DegradationMethod,
  DegradationModelConfig,
} from '@/features/status-check/lib/degradation'
import { getServerErrorMessage } from '@/lib/server-error-message'

import {
  testChannelDegradation,
  type ChannelDegradationProgress,
  type ChannelDegradationResult,
  type DegradationSampleProgress,
} from '../api'

/**
 * A model's check: running (with the live fingerprint samples, and whether an
 * auto check fell back to them), settled with a verdict, or failed before the
 * server gave one. method is the one requested.
 */
export type DegradationCheck =
  | {
      status: 'checking'
      method: DegradationMethod
      fallback: boolean
      loadingReference: boolean
      samples: DegradationSampleProgress[]
    }
  | {
      status: 'done'
      method: DegradationMethod
      result: ChannelDegradationResult
    }
  | { status: 'failed'; method: DegradationMethod; error: string }

// A fingerprint check sends three requests at once.
const BATCH_CONCURRENCY = 3

/**
 * The degradation checks of one channel's models, keyed by model. A stopped
 * or cancelled check leaves its model untested.
 */
export function useDegradationChecks(channelId: number) {
  const { t } = useTranslation()
  const [checks, setChecks] = useState<Record<string, DegradationCheck>>({})
  const [isBatchRunning, setIsBatchRunning] = useState(false)
  const controllers = useRef(new Map<string, AbortController>())
  const batchStopped = useRef(false)

  useEffect(() => {
    const active = controllers.current
    return () => {
      for (const controller of active.values()) controller.abort()
    }
  }, [])

  const setCheck = useCallback((model: string, check?: DegradationCheck) => {
    setChecks((prev) => {
      const next = { ...prev }
      if (check) next[model] = check
      else delete next[model]
      return next
    })
  }, [])

  const run = useCallback(
    async (config: DegradationModelConfig) => {
      const model = config.model
      const method = config.method ?? 'candy'
      const controller = new AbortController()
      controllers.current.set(model, controller)
      setCheck(model, {
        status: 'checking',
        method,
        fallback: false,
        loadingReference: false,
        samples: [],
      })
      const onProgress = (progress: ChannelDegradationProgress) => {
        setChecks((prev) => {
          const current = prev[model]
          if (current?.status !== 'checking') return prev
          const samples = [...current.samples]
          if (progress.sample) samples[progress.sample.index] = progress.sample
          return {
            ...prev,
            [model]: {
              ...current,
              fallback: current.fallback || progress.stage === 'fallback',
              loadingReference: progress.stage === 'loading',
              samples,
            },
          }
        })
      }
      try {
        const result = await testChannelDegradation(channelId, config, {
          signal: controller.signal,
          onProgress,
        })
        setCheck(model, { status: 'done', method, result })
      } catch (error: unknown) {
        setCheck(
          model,
          controller.signal.aborted
            ? undefined
            : {
                status: 'failed',
                method,
                error: getServerErrorMessage(error, t('Check failed')),
              }
        )
      } finally {
        controllers.current.delete(model)
      }
    },
    [channelId, setCheck, t]
  )

  const runBatch = useCallback(
    async (configs: DegradationModelConfig[]) => {
      if (!configs.length) return
      batchStopped.current = false
      setIsBatchRunning(true)
      const queue = [...configs]
      const worker = async () => {
        while (!batchStopped.current) {
          const config = queue.shift()
          if (!config) return
          await run(config)
        }
      }
      await Promise.all(
        Array.from(
          { length: Math.min(BATCH_CONCURRENCY, queue.length) },
          worker
        )
      )
      setIsBatchRunning(false)
    },
    [run]
  )

  const cancel = useCallback((model: string) => {
    controllers.current.get(model)?.abort()
  }, [])

  const stopAll = useCallback(() => {
    batchStopped.current = true
    for (const controller of controllers.current.values()) controller.abort()
  }, [])

  const reset = useCallback(() => setChecks({}), [])

  const isChecking = Object.values(checks).some(
    (check) => check.status === 'checking'
  )

  return {
    checks,
    isChecking,
    isBatchRunning,
    run,
    runBatch,
    cancel,
    stopAll,
    reset,
  }
}
