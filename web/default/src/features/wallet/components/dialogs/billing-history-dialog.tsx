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
import { Search, ReceiptText, ChevronLeft, ChevronRight } from 'lucide-react'
import { useState } from 'react'
import { useTranslation } from 'react-i18next'

import {
  AlertDialog,
  AlertDialogAction,
  AlertDialogCancel,
  AlertDialogContent,
  AlertDialogDescription,
  AlertDialogFooter,
  AlertDialogHeader,
  AlertDialogTitle,
} from '@/components/ui/alert-dialog'
import { Button } from '@/components/ui/button'
import {
  Dialog,
  DialogContent,
  DialogHeader,
  DialogTitle,
} from '@/components/ui/dialog'
import { Input } from '@/components/ui/input'
import {
  Select,
  SelectContent,
  SelectGroup,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from '@/components/ui/select'
import { Skeleton } from '@/components/ui/skeleton'
import { useSystemConfigStore } from '@/stores/system-config-store'

import { useBillingHistory } from '../../hooks/use-billing-history'
import { BillingHistoryRow } from './billing-history-row'

interface BillingHistoryDialogProps {
  open: boolean
  onOpenChange: (open: boolean) => void
}

export function BillingHistoryDialog({
  open,
  onOpenChange,
}: BillingHistoryDialogProps) {
  const { t } = useTranslation()
  const isSystemConfigLoading = useSystemConfigStore((state) => state.loading)
  const {
    records,
    total,
    page,
    pageSize,
    keyword,
    loading: ordersLoading,
    completing,
    isAdmin,
    handlePageChange,
    handlePageSizeChange,
    handleSearch,
    handleCompleteOrder,
  } = useBillingHistory()

  const [confirmTradeNo, setConfirmTradeNo] = useState<string | null>(null)

  const loading = ordersLoading || isSystemConfigLoading
  const totalPages = Math.ceil(total / pageSize)

  const handleConfirmComplete = async () => {
    if (confirmTradeNo) {
      const success = await handleCompleteOrder(confirmTradeNo)
      if (success) {
        setConfirmTradeNo(null)
      }
    }
  }

  return (
    <>
      <Dialog open={open} onOpenChange={onOpenChange}>
        <DialogContent
          initialFocus={false}
          className='flex max-h-[calc(100dvh-2rem)] flex-col gap-0 overflow-hidden max-sm:h-dvh max-sm:max-h-dvh max-sm:max-w-none max-sm:rounded-none sm:max-w-[min(62rem,calc(100vw-3rem))] sm:px-7 sm:py-6 [&_[data-slot=dialog-close]]:top-5 [&_[data-slot=dialog-close]]:right-4 sm:[&_[data-slot=dialog-close]]:top-7 sm:[&_[data-slot=dialog-close]]:right-6'
        >
          <DialogHeader className='mb-4 shrink-0 gap-4 sm:mb-5 sm:flex-row sm:items-center sm:justify-between'>
            <DialogTitle className='flex items-center gap-3 text-xl font-semibold'>
              <span className='bg-primary/10 text-primary grid size-9 place-items-center rounded-lg'>
                <ReceiptText className='size-5' aria-hidden='true' />
              </span>
              {t('Order History')}
            </DialogTitle>
            <div className='relative w-full sm:mr-10 sm:w-64'>
              <Search
                className='text-muted-foreground absolute top-1/2 left-3 size-4 -translate-y-1/2'
                aria-hidden='true'
              />
              <Input
                type='search'
                aria-label={t('Search by order number...')}
                placeholder={t('Search by order number...')}
                value={keyword}
                onChange={(e) => handleSearch(e.target.value)}
                className='h-9 pl-10'
              />
            </div>
          </DialogHeader>
          <div className='min-h-0 overflow-y-auto overscroll-contain max-sm:flex-1'>
            {loading && (
              <div
                className='space-y-3 py-2'
                aria-label={t('Loading...')}
                role='status'
              >
                {[1, 2, 3, 4].map((skeleton) => (
                  <Skeleton key={skeleton} className='h-16 w-full' />
                ))}
              </div>
            )}
            {!loading && records.length === 0 && (
              <div className='text-muted-foreground flex min-h-40 flex-col items-center justify-center py-10 text-center'>
                <p className='text-sm font-medium'>
                  {t('No billing records found')}
                </p>
                <p className='mt-1 text-xs'>
                  {keyword
                    ? t('Try adjusting your search')
                    : t('Your transaction history will appear here')}
                </p>
              </div>
            )}
            {!loading && records.length > 0 && (
              <table
                aria-label={t('Order History')}
                className='w-full text-sm max-lg:block lg:table-fixed'
              >
                <thead className='bg-muted text-muted-foreground sticky top-0 z-10 text-left text-xs max-lg:sr-only [&_th]:h-10 [&_th]:font-medium'>
                  <tr>
                    <th scope='col' className='w-[25%] rounded-l-lg pl-4'>
                      {t('Order time')} / {t('Order number')}
                    </th>
                    <th scope='col' className='w-[18%]'>
                      {t('Payment Method')}
                    </th>
                    <th scope='col' className='text-right'>
                      {t('Top-up amount')}
                    </th>
                    <th scope='col' className='text-right'>
                      {t('Payment amount')}
                    </th>
                    <th scope='col' className='w-[16%] text-center'>
                      {t('Status')}
                    </th>
                    <th
                      scope='col'
                      className='w-[16%] rounded-r-lg pr-4 text-right'
                    >
                      {t('Actions')}
                    </th>
                  </tr>
                </thead>
                <tbody className='max-lg:block'>
                  {records.map((record) => (
                    <BillingHistoryRow
                      key={record.id}
                      record={record}
                      isAdmin={isAdmin}
                      onComplete={setConfirmTradeNo}
                    />
                  ))}
                </tbody>
              </table>
            )}
          </div>
          {total > 0 && (
            <div className='flex w-full shrink-0 flex-wrap items-center justify-between gap-2 border-t pt-4'>
              <span className='text-muted-foreground text-xs tabular-nums sm:text-sm'>
                {(page - 1) * pageSize + 1}–{Math.min(page * pageSize, total)} /{' '}
                {total}
              </span>
              <div className='flex items-center gap-2'>
                <Select
                  items={[
                    { value: '10', label: t('10 / page') },
                    { value: '20', label: t('20 / page') },
                    { value: '50', label: t('50 / page') },
                    { value: '100', label: t('100 / page') },
                  ]}
                  value={pageSize.toString()}
                  onValueChange={(value) =>
                    value !== null &&
                    handlePageSizeChange(Number.parseInt(value))
                  }
                >
                  <SelectTrigger className='h-8 w-[92px] sm:w-28'>
                    <SelectValue />
                  </SelectTrigger>
                  <SelectContent alignItemWithTrigger={false}>
                    <SelectGroup>
                      <SelectItem value='10'>{t('10 / page')}</SelectItem>
                      <SelectItem value='20'>{t('20 / page')}</SelectItem>
                      <SelectItem value='50'>{t('50 / page')}</SelectItem>
                      <SelectItem value='100'>{t('100 / page')}</SelectItem>
                    </SelectGroup>
                  </SelectContent>
                </Select>
                <Button
                  variant='outline'
                  size='icon'
                  aria-label={t('Previous page')}
                  onClick={() => handlePageChange(page - 1)}
                  disabled={loading || page <= 1}
                >
                  <ChevronLeft />
                </Button>
                <span className='text-muted-foreground text-sm tabular-nums'>
                  {page} / {totalPages}
                </span>
                <Button
                  variant='outline'
                  size='icon'
                  aria-label={t('Next page')}
                  onClick={() => handlePageChange(page + 1)}
                  disabled={loading || page >= totalPages}
                >
                  <ChevronRight />
                </Button>
              </div>
            </div>
          )}
        </DialogContent>
      </Dialog>

      {/* Confirm Complete Order Dialog */}
      <AlertDialog
        open={!!confirmTradeNo}
        onOpenChange={(open) => !open && setConfirmTradeNo(null)}
      >
        <AlertDialogContent>
          <AlertDialogHeader>
            <AlertDialogTitle>{t('Complete Order')}</AlertDialogTitle>
            <AlertDialogDescription>
              {t(
                'Are you sure you want to manually complete this order? The user will be credited with the corresponding quota.'
              )}
            </AlertDialogDescription>
          </AlertDialogHeader>
          <AlertDialogFooter>
            <AlertDialogCancel disabled={completing}>
              {t('Cancel')}
            </AlertDialogCancel>
            <AlertDialogAction
              onClick={handleConfirmComplete}
              disabled={completing}
            >
              {completing ? t('Processing...') : t('Confirm')}
            </AlertDialogAction>
          </AlertDialogFooter>
        </AlertDialogContent>
      </AlertDialog>
    </>
  )
}
