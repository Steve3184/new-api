package model

import (
	"cmp"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/setting"
	"github.com/QuantumNous/new-api/setting/operation_setting"
	"gorm.io/gorm"
)

// Revenue statistics count money received through payment gateways: the
// successful top_ups rows, which hold wallet top-ups, redemption-code
// purchases and the history rows of gateway-paid subscriptions. A subscription
// paid from the wallet only spends quota whose top-up was already counted, so
// it is left out. Orders are bucketed in Go, in the admin's time zone, so the
// queries stay plain SQL on every supported database.

const (
	RevenueGranularityDay   = "day"
	RevenueGranularityWeek  = "week"
	RevenueGranularityMonth = "month"
)

const (
	MaxRevenueMonths  = 36
	revenueIdQueryMax = 500
)

// RevenueRange is a range preset ending now: whole days including today, or
// whole calendar months including the current one.
type RevenueRange struct {
	Days   int
	Months int
}

var RevenueRanges = map[string]RevenueRange{
	"7d":  {Days: 7},
	"30d": {Days: 30},
	"90d": {Days: 90},
	"12m": {Months: 12},
}

func IsRevenueGranularity(granularity string) bool {
	switch granularity {
	case RevenueGranularityDay, RevenueGranularityWeek, RevenueGranularityMonth:
		return true
	}
	return false
}

func (r RevenueRange) start(now time.Time) time.Time {
	if r.Months > 0 {
		return revenuePeriodStart(now, RevenueGranularityMonth).AddDate(0, 1-r.Months, 0)
	}
	return revenuePeriodStart(now, RevenueGranularityDay).AddDate(0, 0, 1-r.Days)
}

// revenuePeriodStart is the start of the day, Monday-based week or month that
// holds t, in t's location.
func revenuePeriodStart(t time.Time, granularity string) time.Time {
	day := time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, t.Location())
	switch granularity {
	case RevenueGranularityWeek:
		return day.AddDate(0, 0, -((int(day.Weekday()) + 6) % 7))
	case RevenueGranularityMonth:
		return time.Date(t.Year(), t.Month(), 1, 0, 0, 0, 0, t.Location())
	}
	return day
}

func nextRevenuePeriod(start time.Time, granularity string) time.Time {
	switch granularity {
	case RevenueGranularityWeek:
		return start.AddDate(0, 0, 7)
	case RevenueGranularityMonth:
		return start.AddDate(0, 1, 0)
	}
	return start.AddDate(0, 0, 1)
}

func previousRevenuePeriod(start time.Time, granularity string) time.Time {
	switch granularity {
	case RevenueGranularityWeek:
		return start.AddDate(0, 0, -7)
	case RevenueGranularityMonth:
		return start.AddDate(0, -1, 0)
	}
	return start.AddDate(0, 0, -1)
}

// RevenueMoney is an amount in the report currency, sent rounded to cents.
type RevenueMoney float64

func (m RevenueMoney) MarshalJSON() ([]byte, error) {
	return []byte(strconv.FormatFloat(math.Round(float64(m)*100)/100, 'f', -1, 64)), nil
}

type RevenueAmount struct {
	Amount RevenueMoney `json:"amount"`
	Count  int          `json:"count"`
}

func (a *RevenueAmount) add(amount float64) {
	a.Amount += RevenueMoney(amount)
	a.Count++
}

// RevenueCurrency is the currency every amount is reported in. It follows the
// site's quota display currency; token display reports in USD.
type RevenueCurrency struct {
	Code   string `json:"code"`
	Symbol string `json:"symbol"`
	// UsdRate is how many report-currency units one USD converts to.
	UsdRate float64 `json:"usd_rate"`
	// UsdCnyRate converts CNY orders, as configured for payments.
	UsdCnyRate float64 `json:"usd_cny_rate"`
}

// RevenueSourceTotal totals orders in their original currency. Orders whose
// currency cannot be converted are reported here only.
type RevenueSourceTotal struct {
	Currency  string  `json:"currency"`
	Amount    float64 `json:"amount"`
	Count     int     `json:"count"`
	Converted bool    `json:"converted"`
}

type revenueOrder struct {
	UserId          int
	Money           float64
	PaymentCurrency string
	PaymentMethod   string
	PaymentProvider string
	OrderType       string
	CompleteTime    int64
	CreateTime      int64
}

func (o revenueOrder) paidAt() int64 {
	if o.CompleteTime > 0 {
		return o.CompleteTime
	}
	return o.CreateTime
}

// currency is the currency of the order's money. Older epay and Stripe rows
// were stored without one; crypto orders keep their USD quote.
func (o revenueOrder) currency() string {
	if currency := strings.ToUpper(strings.TrimSpace(o.PaymentCurrency)); currency != "" {
		return currency
	}
	provider := o.PaymentProvider
	if provider == "" {
		provider = o.PaymentMethod
	}
	switch provider {
	case PaymentProviderStripe, PaymentProviderNowPayments, PaymentProviderMonero:
		return "USD"
	case PaymentProviderWaffo:
		if currency := strings.ToUpper(strings.TrimSpace(setting.WaffoCurrency)); currency != "" {
			return currency
		}
		return "USD"
	case PaymentProviderCreem, PaymentProviderWaffoPancake:
		return ""
	}
	return "CNY"
}

// revenuePayment is an order converted to the report currency.
type revenuePayment struct {
	UserId    int
	Amount    float64
	PaidAt    int64
	Method    string
	OrderType string
}

type revenueConverter struct {
	RevenueCurrency
}

func newRevenueConverter() revenueConverter {
	usdCny := operation_setting.USDExchangeRate
	currency := RevenueCurrency{Code: "USD", Symbol: "$", UsdRate: 1, UsdCnyRate: usdCny}
	switch operation_setting.GetQuotaDisplayType() {
	case operation_setting.QuotaDisplayTypeCNY:
		currency.Code, currency.Symbol, currency.UsdRate = "CNY", "¥", usdCny
	case operation_setting.QuotaDisplayTypeCustom:
		currency.Code = "CUSTOM"
		currency.Symbol = operation_setting.GetCurrencySymbol()
		currency.UsdRate = operation_setting.GetUsdToCurrencyRate(usdCny)
	}
	return revenueConverter{currency}
}

func (c revenueConverter) convert(currency string, money float64) (float64, bool) {
	if currency == c.Code {
		return money, true
	}
	if c.UsdRate <= 0 {
		return 0, false
	}
	switch currency {
	case "USD":
		return money * c.UsdRate, true
	case "CNY":
		if c.UsdCnyRate > 0 {
			return money / c.UsdCnyRate * c.UsdRate, true
		}
	}
	return 0, false
}

// payments converts the orders it can and drops the rest; sources reports
// both kinds.
func (c revenueConverter) payments(orders []revenueOrder) []revenuePayment {
	payments := make([]revenuePayment, 0, len(orders))
	for _, order := range orders {
		amount, ok := c.convert(order.currency(), order.Money)
		if !ok {
			continue
		}
		// Epay rows name the wallet (alipay, wxpay); other gateways name themselves.
		method := order.PaymentProvider
		if method == "" || method == PaymentProviderEpay {
			method = order.PaymentMethod
		}
		orderType := order.OrderType
		if orderType == "" {
			orderType = OrderTypeQuota
		}
		payments = append(payments, revenuePayment{
			UserId:    order.UserId,
			Amount:    amount,
			PaidAt:    order.paidAt(),
			Method:    method,
			OrderType: orderType,
		})
	}
	return payments
}

func (c revenueConverter) sources(orders []revenueOrder) []RevenueSourceTotal {
	byCurrency := map[string]*RevenueSourceTotal{}
	for _, order := range orders {
		currency := order.currency()
		total, ok := byCurrency[currency]
		if !ok {
			_, converted := c.convert(currency, 0)
			total = &RevenueSourceTotal{Currency: currency, Converted: converted}
			byCurrency[currency] = total
		}
		total.Amount += order.Money
		total.Count++
	}
	sources := make([]RevenueSourceTotal, 0, len(byCurrency))
	for _, total := range byCurrency {
		total.Amount = math.Round(total.Amount*1e8) / 1e8
		sources = append(sources, *total)
	}
	slices.SortFunc(sources, func(a, b RevenueSourceTotal) int {
		return cmp.Or(cmp.Compare(b.Count, a.Count), cmp.Compare(a.Currency, b.Currency))
	})
	return sources
}

// paidRevenueOrders is the scope of orders that brought money in.
func paidRevenueOrders() *gorm.DB {
	return DB.Model(&TopUp{}).Where(
		"status = ? AND COALESCE(payment_provider, '') <> ? AND COALESCE(payment_method, '') <> ?",
		common.TopUpStatusSuccess, PaymentProviderBalance, PaymentMethodBalance,
	)
}

// loadRevenueOrders returns the paid orders whose payment time falls in
// [start, end).
func loadRevenueOrders(start time.Time, end time.Time) ([]revenueOrder, error) {
	from, to := start.Unix(), end.Unix()
	var orders []revenueOrder
	err := paidRevenueOrders().
		Select("user_id, COALESCE(money, 0) AS money, COALESCE(payment_currency, '') AS payment_currency, "+
			"COALESCE(payment_method, '') AS payment_method, COALESCE(payment_provider, '') AS payment_provider, "+
			"COALESCE(order_type, '') AS order_type, COALESCE(complete_time, 0) AS complete_time, COALESCE(create_time, 0) AS create_time").
		Where("((complete_time >= ? AND complete_time < ?) OR ((complete_time IS NULL OR complete_time = 0) AND create_time >= ? AND create_time < ?))",
			from, to, from, to).
		Find(&orders).Error
	return orders, err
}

type RevenuePeriod struct {
	Start   int64         `json:"start"`
	Current RevenueAmount `json:"current"`
	// Previous covers the previous period up to the same elapsed time.
	Previous     RevenueAmount `json:"previous"`
	PreviousFull RevenueAmount `json:"previous_full"`
}

type RevenueOverview struct {
	Currency RevenueCurrency `json:"currency"`
	Timezone string          `json:"timezone"`
	Now      int64           `json:"now"`
	Today    RevenuePeriod   `json:"today"`
	Week     RevenuePeriod   `json:"week"`
	Month    RevenuePeriod   `json:"month"`
	// Sources covers the current month.
	Sources []RevenueSourceTotal `json:"sources"`
}

// GetRevenueOverview compares today, this week and this month with the
// previous period up to the same elapsed time, so a morning is not compared
// with a whole day. now carries the report time zone.
func GetRevenueOverview(now time.Time) (*RevenueOverview, error) {
	converter := newRevenueConverter()
	overview := &RevenueOverview{Currency: converter.RevenueCurrency, Timezone: now.Location().String(), Now: now.Unix()}
	end := now.Add(time.Second)
	type window struct {
		period                              *RevenuePeriod
		start, previous, previousElapsedEnd int64
	}
	windows := make([]window, 0, 3)
	earliest := now
	for _, item := range []struct {
		period      *RevenuePeriod
		granularity string
	}{
		{&overview.Today, RevenueGranularityDay},
		{&overview.Week, RevenueGranularityWeek},
		{&overview.Month, RevenueGranularityMonth},
	} {
		start := revenuePeriodStart(now, item.granularity)
		previous := previousRevenuePeriod(start, item.granularity)
		previousElapsedEnd := min(previous.Add(end.Sub(start)).Unix(), start.Unix())
		item.period.Start = start.Unix()
		windows = append(windows, window{item.period, start.Unix(), previous.Unix(), previousElapsedEnd})
		if previous.Before(earliest) {
			earliest = previous
		}
	}
	orders, err := loadRevenueOrders(earliest, end)
	if err != nil {
		return nil, err
	}
	for _, payment := range converter.payments(orders) {
		for _, w := range windows {
			switch {
			case payment.PaidAt >= w.start:
				w.period.Current.add(payment.Amount)
			case payment.PaidAt >= w.previous:
				w.period.PreviousFull.add(payment.Amount)
				if payment.PaidAt < w.previousElapsedEnd {
					w.period.Previous.add(payment.Amount)
				}
			}
		}
	}
	overview.Sources = converter.sources(slices.DeleteFunc(orders, func(order revenueOrder) bool {
		return order.paidAt() < overview.Month.Start
	}))
	return overview, nil
}

type RevenueBucket struct {
	Start int64 `json:"start"`
	RevenueAmount
}

type RevenueBreakdown struct {
	Key string `json:"key"`
	RevenueAmount
}

type RevenueTrend struct {
	Currency    RevenueCurrency      `json:"currency"`
	Timezone    string               `json:"timezone"`
	Granularity string               `json:"granularity"`
	Start       int64                `json:"start"`
	End         int64                `json:"end"`
	Total       RevenueAmount        `json:"total"`
	Buckets     []RevenueBucket      `json:"buckets"`
	ByMethod    []RevenueBreakdown   `json:"by_method"`
	ByOrderType []RevenueBreakdown   `json:"by_order_type"`
	Sources     []RevenueSourceTotal `json:"sources"`
}

// revenueBreakdown sorts totals by amount, largest first.
func revenueBreakdown(totals map[string]*RevenueAmount) []RevenueBreakdown {
	breakdown := make([]RevenueBreakdown, 0, len(totals))
	for key, total := range totals {
		breakdown = append(breakdown, RevenueBreakdown{Key: key, RevenueAmount: *total})
	}
	slices.SortFunc(breakdown, func(a, b RevenueBreakdown) int {
		return cmp.Or(cmp.Compare(b.Amount, a.Amount), cmp.Compare(a.Key, b.Key))
	})
	return breakdown
}

// GetRevenueTrend buckets the range by day, week or month. The range is
// widened to the start of its first bucket so every bucket is complete.
func GetRevenueTrend(now time.Time, granularity string, revenueRange RevenueRange) (*RevenueTrend, error) {
	converter := newRevenueConverter()
	start := revenuePeriodStart(revenueRange.start(now), granularity)
	end := now.Add(time.Second)
	orders, err := loadRevenueOrders(start, end)
	if err != nil {
		return nil, err
	}
	trend := &RevenueTrend{
		Currency:    converter.RevenueCurrency,
		Timezone:    now.Location().String(),
		Granularity: granularity,
		Start:       start.Unix(),
		End:         end.Unix(),
		Buckets:     []RevenueBucket{},
		Sources:     converter.sources(orders),
	}
	bucketIndex := map[int64]int{}
	for bucket := start; bucket.Before(end); bucket = nextRevenuePeriod(bucket, granularity) {
		bucketIndex[bucket.Unix()] = len(trend.Buckets)
		trend.Buckets = append(trend.Buckets, RevenueBucket{Start: bucket.Unix()})
	}
	byMethod, byOrderType := map[string]*RevenueAmount{}, map[string]*RevenueAmount{}
	for _, payment := range converter.payments(orders) {
		bucket := revenuePeriodStart(time.Unix(payment.PaidAt, 0).In(now.Location()), granularity).Unix()
		index, ok := bucketIndex[bucket]
		if !ok {
			continue
		}
		trend.Buckets[index].add(payment.Amount)
		trend.Total.add(payment.Amount)
		if byMethod[payment.Method] == nil {
			byMethod[payment.Method] = &RevenueAmount{}
		}
		byMethod[payment.Method].add(payment.Amount)
		if byOrderType[payment.OrderType] == nil {
			byOrderType[payment.OrderType] = &RevenueAmount{}
		}
		byOrderType[payment.OrderType].add(payment.Amount)
	}
	trend.ByMethod = revenueBreakdown(byMethod)
	trend.ByOrderType = revenueBreakdown(byOrderType)
	return trend, nil
}

type revenuePayerHistory struct {
	UserId      int
	OrderCount  int64
	FirstPaidAt int64
}

// loadRevenuePayerHistories returns each user's lifetime paid order count and
// first payment time.
func loadRevenuePayerHistories(userIds []int) (map[int]revenuePayerHistory, error) {
	histories := make(map[int]revenuePayerHistory, len(userIds))
	for chunk := range slices.Chunk(userIds, revenueIdQueryMax) {
		var rows []revenuePayerHistory
		err := paidRevenueOrders().
			Select("user_id, COUNT(*) AS order_count, "+
				"MIN(CASE WHEN COALESCE(complete_time, 0) > 0 THEN complete_time ELSE COALESCE(create_time, 0) END) AS first_paid_at").
			Where("user_id IN ?", chunk).
			Group("user_id").
			Scan(&rows).Error
		if err != nil {
			return nil, err
		}
		for _, row := range rows {
			histories[row.UserId] = row
		}
	}
	return histories, nil
}

type revenueUser struct {
	Id          int
	Username    string
	DisplayName string
	CreatedAt   int64
}

// loadRevenueUsers includes deleted users, whose payments still count.
func loadRevenueUsers(userIds []int) (map[int]revenueUser, error) {
	users := make(map[int]revenueUser, len(userIds))
	for chunk := range slices.Chunk(userIds, revenueIdQueryMax) {
		var rows []revenueUser
		err := DB.Unscoped().Model(&User{}).
			Select("id, COALESCE(username, '') AS username, COALESCE(display_name, '') AS display_name, COALESCE(created_at, 0) AS created_at").
			Where("id IN ?", chunk).
			Scan(&rows).Error
		if err != nil {
			return nil, err
		}
		for _, row := range rows {
			users[row.Id] = row
		}
	}
	return users, nil
}

type revenuePayerTotal struct {
	UserId int
	RevenueAmount
	LastPaidAt int64
}

// revenuePayerTotals totals payments per user, highest revenue first.
func revenuePayerTotals(payments []revenuePayment) []revenuePayerTotal {
	byUser := map[int]*revenuePayerTotal{}
	for _, payment := range payments {
		total, ok := byUser[payment.UserId]
		if !ok {
			total = &revenuePayerTotal{UserId: payment.UserId}
			byUser[payment.UserId] = total
		}
		total.add(payment.Amount)
		total.LastPaidAt = max(total.LastPaidAt, payment.PaidAt)
	}
	totals := make([]revenuePayerTotal, 0, len(byUser))
	for _, total := range byUser {
		totals = append(totals, *total)
	}
	slices.SortFunc(totals, func(a, b revenuePayerTotal) int {
		return cmp.Or(cmp.Compare(b.Amount, a.Amount), cmp.Compare(a.UserId, b.UserId))
	})
	return totals
}

type RevenuePayers struct {
	Currency        RevenueCurrency `json:"currency"`
	Timezone        string          `json:"timezone"`
	Start           int64           `json:"start"`
	End             int64           `json:"end"`
	Revenue         RevenueMoney    `json:"revenue"`
	Orders          int             `json:"orders"`
	Payers          int             `json:"payers"`
	FirstTimePayers int             `json:"first_time_payers"`
	Arppu           RevenueMoney    `json:"arppu"`
	OrdersPerPayer  float64         `json:"orders_per_payer"`
	// RepeatPayers have two or more paid orders in their lifetime.
	RepeatPayers       int     `json:"repeat_payers"`
	RepeatRate         float64 `json:"repeat_rate"`
	RepeatRevenueShare float64 `json:"repeat_revenue_share"`
	// AvgDaysToFirstPayment averages registration to first payment over the
	// first-time payers whose registration time is known.
	AvgDaysToFirstPayment *float64             `json:"avg_days_to_first_payment"`
	Top5RevenueShare      float64              `json:"top5_revenue_share"`
	Sources               []RevenueSourceTotal `json:"sources"`
}

// GetRevenuePayers describes the paying users of the range. Rates and shares
// are fractions between 0 and 1.
func GetRevenuePayers(now time.Time, revenueRange RevenueRange) (*RevenuePayers, error) {
	converter := newRevenueConverter()
	start := revenueRange.start(now)
	end := now.Add(time.Second)
	orders, err := loadRevenueOrders(start, end)
	if err != nil {
		return nil, err
	}
	payers := &RevenuePayers{
		Currency: converter.RevenueCurrency,
		Timezone: now.Location().String(),
		Start:    start.Unix(),
		End:      end.Unix(),
		Sources:  converter.sources(orders),
	}
	totals := revenuePayerTotals(converter.payments(orders))
	if len(totals) == 0 {
		return payers, nil
	}
	userIds := make([]int, 0, len(totals))
	for _, total := range totals {
		userIds = append(userIds, total.UserId)
		payers.Revenue += total.Amount
		payers.Orders += total.Count
	}
	histories, err := loadRevenuePayerHistories(userIds)
	if err != nil {
		return nil, err
	}
	users, err := loadRevenueUsers(userIds)
	if err != nil {
		return nil, err
	}
	var repeatRevenue, top5Revenue RevenueMoney
	var waitDays float64
	waitCount := 0
	for i, total := range totals {
		if i < 5 {
			top5Revenue += total.Amount
		}
		history := histories[total.UserId]
		if history.OrderCount >= 2 {
			payers.RepeatPayers++
			repeatRevenue += total.Amount
		}
		if history.FirstPaidAt < payers.Start {
			continue
		}
		payers.FirstTimePayers++
		if createdAt := users[total.UserId].CreatedAt; createdAt > 0 && createdAt <= history.FirstPaidAt {
			waitDays += float64(history.FirstPaidAt-createdAt) / 86400
			waitCount++
		}
	}
	payers.Payers = len(totals)
	payers.Arppu = payers.Revenue / RevenueMoney(payers.Payers)
	payers.OrdersPerPayer = float64(payers.Orders) / float64(payers.Payers)
	payers.RepeatRate = float64(payers.RepeatPayers) / float64(payers.Payers)
	if payers.Revenue > 0 {
		payers.RepeatRevenueShare = float64(repeatRevenue / payers.Revenue)
		payers.Top5RevenueShare = float64(top5Revenue / payers.Revenue)
	}
	if waitCount > 0 {
		average := waitDays / float64(waitCount)
		payers.AvgDaysToFirstPayment = &average
	}
	return payers, nil
}

type RevenueMonth struct {
	Start int64 `json:"start"`
	RevenueAmount
	AvgOrderValue  RevenueMoney `json:"avg_order_value"`
	PreviousAmount RevenueMoney `json:"previous_amount"`
}

type RevenueMonthly struct {
	Currency RevenueCurrency `json:"currency"`
	Timezone string          `json:"timezone"`
	// Months lists the newest month first.
	Months  []RevenueMonth       `json:"months"`
	Sources []RevenueSourceTotal `json:"sources"`
}

// GetRevenueMonthly summarizes the last months, the current one included. One
// more month is read so the oldest row has a previous amount.
func GetRevenueMonthly(now time.Time, months int) (*RevenueMonthly, error) {
	months = min(max(months, 1), MaxRevenueMonths)
	converter := newRevenueConverter()
	current := revenuePeriodStart(now, RevenueGranularityMonth)
	start := current.AddDate(0, -months, 0)
	orders, err := loadRevenueOrders(start, now.Add(time.Second))
	if err != nil {
		return nil, err
	}
	// buckets[0] is the extra month before the reported ones.
	buckets := make([]RevenueAmount, months+1)
	bucketIndex := map[int64]int{}
	for i, month := 0, start; i <= months; i, month = i+1, month.AddDate(0, 1, 0) {
		bucketIndex[month.Unix()] = i
	}
	for _, payment := range converter.payments(orders) {
		month := revenuePeriodStart(time.Unix(payment.PaidAt, 0).In(now.Location()), RevenueGranularityMonth).Unix()
		if index, ok := bucketIndex[month]; ok {
			buckets[index].add(payment.Amount)
		}
	}
	monthly := &RevenueMonthly{
		Currency: converter.RevenueCurrency,
		Timezone: now.Location().String(),
		Months:   make([]RevenueMonth, 0, months),
		Sources:  converter.sources(slices.DeleteFunc(orders, func(order revenueOrder) bool { return order.paidAt() < start.AddDate(0, 1, 0).Unix() })),
	}
	for i := months; i >= 1; i-- {
		month := RevenueMonth{
			Start:          start.AddDate(0, i, 0).Unix(),
			RevenueAmount:  buckets[i],
			PreviousAmount: buckets[i-1].Amount,
		}
		if month.Count > 0 {
			month.AvgOrderValue = month.Amount / RevenueMoney(month.Count)
		}
		monthly.Months = append(monthly.Months, month)
	}
	return monthly, nil
}

type RevenueTopUser struct {
	UserId      int    `json:"user_id"`
	Username    string `json:"username"`
	DisplayName string `json:"display_name"`
	RevenueAmount
	LastPaidAt int64 `json:"last_paid_at"`
}

type RevenueTopUsers struct {
	Currency RevenueCurrency      `json:"currency"`
	Timezone string               `json:"timezone"`
	Start    int64                `json:"start"`
	End      int64                `json:"end"`
	Total    RevenueAmount        `json:"total"`
	Users    []RevenueTopUser     `json:"users"`
	Sources  []RevenueSourceTotal `json:"sources"`
}

// GetRevenueTopUsers ranks the users who paid the most in the range.
func GetRevenueTopUsers(now time.Time, revenueRange RevenueRange, limit int) (*RevenueTopUsers, error) {
	converter := newRevenueConverter()
	start := revenueRange.start(now)
	end := now.Add(time.Second)
	orders, err := loadRevenueOrders(start, end)
	if err != nil {
		return nil, err
	}
	totals := revenuePayerTotals(converter.payments(orders))
	ranking := &RevenueTopUsers{
		Currency: converter.RevenueCurrency,
		Timezone: now.Location().String(),
		Start:    start.Unix(),
		End:      end.Unix(),
		Users:    []RevenueTopUser{},
		Sources:  converter.sources(orders),
	}
	for _, total := range totals {
		ranking.Total.Amount += total.Amount
		ranking.Total.Count += total.Count
	}
	totals = totals[:min(len(totals), max(limit, 1))]
	userIds := make([]int, 0, len(totals))
	for _, total := range totals {
		userIds = append(userIds, total.UserId)
	}
	users, err := loadRevenueUsers(userIds)
	if err != nil {
		return nil, err
	}
	for _, total := range totals {
		user := users[total.UserId]
		ranking.Users = append(ranking.Users, RevenueTopUser{
			UserId:        total.UserId,
			Username:      user.Username,
			DisplayName:   user.DisplayName,
			RevenueAmount: total.RevenueAmount,
			LastPaidAt:    total.LastPaidAt,
		})
	}
	return ranking, nil
}
