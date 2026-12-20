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
import { zodResolver } from '@hookform/resolvers/zod'
import { useQuery } from '@tanstack/react-query'
import { Shuffle } from 'lucide-react'
import { useEffect, useState } from 'react'
import { useForm, useWatch } from 'react-hook-form'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'

import { DateTimePicker } from '@/components/datetime-picker'
import {
  SideDrawerSection,
  sideDrawerContentClassName,
  sideDrawerFooterClassName,
  sideDrawerFormClassName,
  sideDrawerHeaderClassName,
  sideDrawerSwitchItemClassName,
} from '@/components/drawer-layout'
import { Button } from '@/components/ui/button'
import { Checkbox } from '@/components/ui/checkbox'
import {
  Form,
  FormControl,
  FormDescription,
  FormField,
  FormItem,
  FormLabel,
  FormMessage,
} from '@/components/ui/form'
import { Input } from '@/components/ui/input'
import {
  Sheet,
  SheetClose,
  SheetContent,
  SheetDescription,
  SheetFooter,
  SheetHeader,
  SheetTitle,
} from '@/components/ui/sheet'
import { Switch } from '@/components/ui/switch'
import { ToggleGroup, ToggleGroupItem } from '@/components/ui/toggle-group'
import { getAdminPlans } from '@/features/subscriptions/api'
import { getCurrencyLabel } from '@/lib/currency'
import { getEditableQuotaStep } from '@/lib/format'
import { handleServerError } from '@/lib/handle-server-error'
import { addTimeToDate } from '@/lib/time'

import { createPromoCode, updatePromoCode } from '../api'
import {
  PROMO_FORM_DEFAULT_VALUES,
  generatePromoCode,
  getPromoFormSchema,
  promoFormToPayload,
  promoToFormValues,
  type PromoFormValues,
} from '../lib/promo-form'
import type { PromoCode } from '../types'

interface PromoCodeDrawerProps {
  open: boolean
  onOpenChange: (open: boolean) => void
  /** The code being edited; absent when creating one. */
  promo?: PromoCode | null
  onSaved: () => void
}

function NumberInput(props: {
  value: number
  onChange: (value: number) => void
  step?: number
  integer?: boolean
}) {
  return (
    <Input
      type='number'
      min={0}
      step={props.integer ? 1 : props.step}
      value={Number.isFinite(props.value) ? props.value : 0}
      onChange={(event) => {
        const parsed = props.integer
          ? Number.parseInt(event.target.value, 10)
          : Number.parseFloat(event.target.value)
        props.onChange(Number.isFinite(parsed) ? parsed : 0)
      }}
    />
  )
}

/** Create or edit a promo code: its mode, value, conditions and limits. */
export function PromoCodeDrawer(props: PromoCodeDrawerProps) {
  const { t } = useTranslation()
  const [submitting, setSubmitting] = useState(false)
  const isUpdate = !!props.promo
  const form = useForm<PromoFormValues>({
    resolver: zodResolver(getPromoFormSchema(t)),
    defaultValues: PROMO_FORM_DEFAULT_VALUES,
  })

  useEffect(() => {
    if (!props.open) return
    form.reset(
      props.promo
        ? promoToFormValues(props.promo)
        : { ...PROMO_FORM_DEFAULT_VALUES, code: generatePromoCode() }
    )
  }, [props.open, props.promo, form])

  const { data: plans = [] } = useQuery({
    queryKey: ['promo-code-plans'],
    queryFn: async () => (await getAdminPlans()).data ?? [],
    enabled: props.open,
    staleTime: 60_000,
  })

  const mode = useWatch({ control: form.control, name: 'mode' })
  const valueType = useWatch({ control: form.control, name: 'value_type' })
  const scopeSubscription = useWatch({
    control: form.control,
    name: 'scope_subscription',
  })
  const currency = getCurrencyLabel()
  const quotaStep = getEditableQuotaStep()

  const onSubmit = async (values: PromoFormValues) => {
    setSubmitting(true)
    try {
      const payload = promoFormToPayload(values)
      const result = props.promo
        ? await updatePromoCode({ ...payload, id: props.promo.id })
        : await createPromoCode(payload)
      if (!result.success) {
        handleServerError(result)
        return
      }
      toast.success(
        props.promo ? t('Promo code updated') : t('Promo code created')
      )
      props.onOpenChange(false)
      props.onSaved()
    } catch (error) {
      handleServerError(error)
    } finally {
      setSubmitting(false)
    }
  }

  const setPeriod = (months: number, days: number) => {
    form.setValue('ends_at', addTimeToDate(months, days, 0) ?? null, {
      shouldValidate: true,
    })
  }

  const valueLabel = mode === 'discount' ? t('Discount') : t('Bonus')

  return (
    <Sheet open={props.open} onOpenChange={props.onOpenChange}>
      <SheetContent className={sideDrawerContentClassName('sm:max-w-[600px]')}>
        <SheetHeader className={sideDrawerHeaderClassName()}>
          <SheetTitle>
            {isUpdate ? t('Edit Promo Code') : t('Create Promo Code')}
          </SheetTitle>
          <SheetDescription>
            {t(
              'A discount lowers the price; a bonus charges the full price and adds extra balance.'
            )}
          </SheetDescription>
        </SheetHeader>
        <Form {...form}>
          <form
            id='promo-code-form'
            onSubmit={form.handleSubmit(onSubmit)}
            className={sideDrawerFormClassName()}
          >
            <fieldset disabled={submitting} className='contents'>
              <SideDrawerSection>
                <FormField
                  control={form.control}
                  name='code'
                  render={({ field }) => (
                    <FormItem>
                      <FormLabel>{t('Promo code')}</FormLabel>
                      <div className='grid grid-cols-[minmax(0,1fr)_auto] gap-2'>
                        <FormControl>
                          <Input
                            {...field}
                            className='font-mono uppercase'
                            autoComplete='off'
                            spellCheck={false}
                          />
                        </FormControl>
                        <Button
                          type='button'
                          variant='outline'
                          onClick={() =>
                            form.setValue('code', generatePromoCode(), {
                              shouldValidate: true,
                            })
                          }
                        >
                          <Shuffle aria-hidden='true' />
                          {t('Random')}
                        </Button>
                      </div>
                      <FormDescription>
                        {t(
                          'Users type this code at checkout; letters are not case-sensitive.'
                        )}
                      </FormDescription>
                      <FormMessage />
                    </FormItem>
                  )}
                />
                <FormField
                  control={form.control}
                  name='name'
                  render={({ field }) => (
                    <FormItem>
                      <FormLabel>{t('Name')}</FormLabel>
                      <FormControl>
                        <Input
                          {...field}
                          placeholder={t('e.g. Spring campaign')}
                        />
                      </FormControl>
                      <FormMessage />
                    </FormItem>
                  )}
                />
                <FormField
                  control={form.control}
                  name='enabled'
                  render={({ field }) => (
                    <FormItem className={sideDrawerSwitchItemClassName()}>
                      <FormLabel>{t('Enabled')}</FormLabel>
                      <FormControl>
                        <Switch
                          checked={field.value}
                          onCheckedChange={field.onChange}
                        />
                      </FormControl>
                    </FormItem>
                  )}
                />
              </SideDrawerSection>

              <SideDrawerSection>
                <FormField
                  control={form.control}
                  name='mode'
                  render={({ field }) => (
                    <FormItem>
                      <FormLabel>{t('Mode')}</FormLabel>
                      <ToggleGroup
                        value={[field.value]}
                        onValueChange={(values) => {
                          if (
                            values[0] === 'discount' ||
                            values[0] === 'bonus'
                          ) {
                            field.onChange(values[0])
                          }
                        }}
                        variant='outline'
                        aria-label={t('Mode')}
                      >
                        <ToggleGroupItem value='discount'>
                          {t('Discount mode')}
                        </ToggleGroupItem>
                        <ToggleGroupItem value='bonus'>
                          {t('Bonus mode')}
                        </ToggleGroupItem>
                      </ToggleGroup>
                      <FormDescription>
                        {mode === 'discount'
                          ? t(
                              'The user pays less. Stripe top-ups, Creem and fixed product prices cannot take a discount.'
                            )
                          : t(
                              'The user pays the full price and gets the bonus added to their balance. Works with every payment method.'
                            )}
                      </FormDescription>
                    </FormItem>
                  )}
                />
                <FormField
                  control={form.control}
                  name='value_type'
                  render={({ field }) => (
                    <FormItem>
                      <FormLabel>{valueLabel}</FormLabel>
                      <ToggleGroup
                        value={[field.value]}
                        onValueChange={(values) => {
                          if (
                            values[0] === 'percent' ||
                            values[0] === 'fixed'
                          ) {
                            field.onChange(values[0])
                          }
                        }}
                        variant='outline'
                        size='sm'
                        aria-label={valueLabel}
                      >
                        <ToggleGroupItem value='percent'>
                          {t('Percentage')}
                        </ToggleGroupItem>
                        <ToggleGroupItem value='fixed'>
                          {t('Fixed amount')}
                        </ToggleGroupItem>
                      </ToggleGroup>
                    </FormItem>
                  )}
                />
                {valueType === 'percent' ? (
                  <div className='grid grid-cols-2 gap-3'>
                    <FormField
                      control={form.control}
                      name='percent'
                      render={({ field }) => (
                        <FormItem>
                          <FormLabel>
                            {mode === 'discount'
                              ? t('Percent off')
                              : t('Bonus percent')}
                          </FormLabel>
                          <FormControl>
                            <NumberInput
                              value={field.value}
                              onChange={field.onChange}
                              step={0.1}
                            />
                          </FormControl>
                          <FormMessage />
                        </FormItem>
                      )}
                    />
                    <FormField
                      control={form.control}
                      name='max_amount'
                      render={({ field }) => (
                        <FormItem>
                          <FormLabel>
                            {t('Cap ({{currency}})', { currency })}
                          </FormLabel>
                          <FormControl>
                            <NumberInput
                              value={field.value}
                              onChange={field.onChange}
                              step={quotaStep}
                            />
                          </FormControl>
                          <FormDescription>
                            {t('0 means no cap')}
                          </FormDescription>
                          <FormMessage />
                        </FormItem>
                      )}
                    />
                  </div>
                ) : (
                  <FormField
                    control={form.control}
                    name='fixed_amount'
                    render={({ field }) => (
                      <FormItem>
                        <FormLabel>
                          {mode === 'discount'
                            ? t('Amount off ({{currency}})', { currency })
                            : t('Bonus amount ({{currency}})', { currency })}
                        </FormLabel>
                        <FormControl>
                          <NumberInput
                            value={field.value}
                            onChange={field.onChange}
                            step={quotaStep}
                          />
                        </FormControl>
                        <FormMessage />
                      </FormItem>
                    )}
                  />
                )}
                <FormField
                  control={form.control}
                  name='min_order_amount'
                  render={({ field }) => (
                    <FormItem>
                      <FormLabel>
                        {t('Minimum order ({{currency}})', { currency })}
                      </FormLabel>
                      <FormControl>
                        <NumberInput
                          value={field.value}
                          onChange={field.onChange}
                          step={quotaStep}
                        />
                      </FormControl>
                      <FormDescription>
                        {t(
                          '0 means any order. Measured on the top-up amount or the plan price.'
                        )}
                      </FormDescription>
                      <FormMessage />
                    </FormItem>
                  )}
                />
                <FormField
                  control={form.control}
                  name='stack_with_amount_discount'
                  render={({ field }) => (
                    <FormItem className={sideDrawerSwitchItemClassName()}>
                      <div className='space-y-1'>
                        <FormLabel>
                          {t('Stack with amount discounts')}
                        </FormLabel>
                        <FormDescription>
                          {t(
                            'Off: an order gets whichever of the two is better. On: both apply.'
                          )}
                        </FormDescription>
                      </div>
                      <FormControl>
                        <Switch
                          checked={field.value}
                          onCheckedChange={field.onChange}
                        />
                      </FormControl>
                    </FormItem>
                  )}
                />
              </SideDrawerSection>

              <SideDrawerSection>
                <FormItem>
                  <FormLabel>{t('Applies to')}</FormLabel>
                  <div className='flex flex-wrap gap-4'>
                    <FormField
                      control={form.control}
                      name='scope_topup'
                      render={({ field }) => (
                        <label className='flex items-center gap-2 text-sm'>
                          <Checkbox
                            checked={field.value}
                            onCheckedChange={(value) => field.onChange(!!value)}
                          />
                          {t('Top-ups')}
                        </label>
                      )}
                    />
                    <FormField
                      control={form.control}
                      name='scope_subscription'
                      render={({ field }) => (
                        <label className='flex items-center gap-2 text-sm'>
                          <Checkbox
                            checked={field.value}
                            onCheckedChange={(value) => field.onChange(!!value)}
                          />
                          {t('Subscriptions')}
                        </label>
                      )}
                    />
                  </div>
                  <p className='text-destructive text-sm'>
                    {form.formState.errors.scope_topup?.message}
                  </p>
                </FormItem>
                {scopeSubscription && (
                  <FormField
                    control={form.control}
                    name='plan_ids'
                    render={({ field }) => (
                      <FormItem>
                        <FormLabel>{t('Plans')}</FormLabel>
                        <div className='grid gap-2 sm:grid-cols-2'>
                          {plans.map(({ plan }) => (
                            <label
                              key={plan.id}
                              className='flex items-center gap-2 text-sm'
                            >
                              <Checkbox
                                checked={field.value.includes(plan.id)}
                                onCheckedChange={(checked) =>
                                  field.onChange(
                                    checked
                                      ? [...field.value, plan.id]
                                      : field.value.filter(
                                          (id) => id !== plan.id
                                        )
                                  )
                                }
                              />
                              <span className='truncate'>
                                {plan.title} (#{plan.id})
                              </span>
                            </label>
                          ))}
                        </div>
                        <FormDescription>
                          {t('Leave all unchecked to allow every plan.')}
                        </FormDescription>
                      </FormItem>
                    )}
                  />
                )}
                <FormField
                  control={form.control}
                  name='allowed_groups'
                  render={({ field }) => (
                    <FormItem>
                      <FormLabel>{t('User groups')}</FormLabel>
                      <FormControl>
                        <Input {...field} placeholder='default,vip' />
                      </FormControl>
                      <FormDescription>
                        {t(
                          'Comma-separated; leave empty to allow every group.'
                        )}
                      </FormDescription>
                    </FormItem>
                  )}
                />
                <FormField
                  control={form.control}
                  name='new_payer_only'
                  render={({ field }) => (
                    <FormItem className={sideDrawerSwitchItemClassName()}>
                      <div className='space-y-1'>
                        <FormLabel>{t('New payers only')}</FormLabel>
                        <FormDescription>
                          {t('Only users who have never paid can use it.')}
                        </FormDescription>
                      </div>
                      <FormControl>
                        <Switch
                          checked={field.value}
                          onCheckedChange={field.onChange}
                        />
                      </FormControl>
                    </FormItem>
                  )}
                />
              </SideDrawerSection>

              <SideDrawerSection>
                <div className='grid grid-cols-2 gap-3'>
                  <FormField
                    control={form.control}
                    name='total_limit'
                    render={({ field }) => (
                      <FormItem>
                        <FormLabel>{t('Total uses')}</FormLabel>
                        <FormControl>
                          <NumberInput
                            value={field.value}
                            onChange={field.onChange}
                            integer
                          />
                        </FormControl>
                        <FormDescription>
                          {t('0 means unlimited')}
                        </FormDescription>
                        <FormMessage />
                      </FormItem>
                    )}
                  />
                  <FormField
                    control={form.control}
                    name='per_user_limit'
                    render={({ field }) => (
                      <FormItem>
                        <FormLabel>{t('Uses per user')}</FormLabel>
                        <FormControl>
                          <NumberInput
                            value={field.value}
                            onChange={field.onChange}
                            integer
                          />
                        </FormControl>
                        <FormDescription>
                          {t('0 means unlimited')}
                        </FormDescription>
                        <FormMessage />
                      </FormItem>
                    )}
                  />
                </div>
                <FormField
                  control={form.control}
                  name='starts_at'
                  render={({ field }) => (
                    <FormItem>
                      <FormLabel>{t('Starts at')}</FormLabel>
                      <FormControl>
                        <DateTimePicker
                          value={field.value ?? undefined}
                          onChange={(date) => field.onChange(date ?? null)}
                          placeholder={t('Immediately')}
                        />
                      </FormControl>
                      <FormMessage />
                    </FormItem>
                  )}
                />
                <FormField
                  control={form.control}
                  name='ends_at'
                  render={({ field }) => (
                    <FormItem>
                      <FormLabel>{t('Ends at')}</FormLabel>
                      <div className='flex flex-col gap-2'>
                        <FormControl>
                          <DateTimePicker
                            value={field.value ?? undefined}
                            onChange={(date) => field.onChange(date ?? null)}
                            placeholder={t('Never expires')}
                          />
                        </FormControl>
                        <div className='grid grid-cols-4 gap-1.5 sm:flex sm:gap-2'>
                          <Button
                            type='button'
                            variant='outline'
                            size='sm'
                            onClick={() =>
                              form.setValue('ends_at', null, {
                                shouldValidate: true,
                              })
                            }
                          >
                            {t('Never')}
                          </Button>
                          <Button
                            type='button'
                            variant='outline'
                            size='sm'
                            onClick={() => setPeriod(1, 0)}
                          >
                            {t('1M')}
                          </Button>
                          <Button
                            type='button'
                            variant='outline'
                            size='sm'
                            onClick={() => setPeriod(0, 7)}
                          >
                            {t('1W')}
                          </Button>
                          <Button
                            type='button'
                            variant='outline'
                            size='sm'
                            onClick={() => setPeriod(0, 1)}
                          >
                            {t('1 Day')}
                          </Button>
                        </div>
                      </div>
                      <FormMessage />
                    </FormItem>
                  )}
                />
              </SideDrawerSection>
            </fieldset>
          </form>
        </Form>
        <SheetFooter className={sideDrawerFooterClassName()}>
          <SheetClose render={<Button variant='outline' />}>
            {t('Close')}
          </SheetClose>
          <Button form='promo-code-form' type='submit' disabled={submitting}>
            {submitting ? t('Saving...') : t('Save changes')}
          </Button>
        </SheetFooter>
      </SheetContent>
    </Sheet>
  )
}
