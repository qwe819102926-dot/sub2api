export default {
  rechargeSubscription: {
    adminTitle: '充值达标赠订阅', adminHint: '指定活动日期内，累计成功充值满设定金额，自动赠送指定订阅，每人每场活动一次。按实付金额扣除对应退款统计，不计赠送额度、充值倍率或订阅购买。不会按月重置。退款仅调减进度，已发订阅需管理员处理。新活动默认关闭。',
    selectCampaign: '管理活动', newCampaign: '新建活动', enabled: '启用活动（关闭暂停自动赠送）', titleLabel: '活动名称', startDate: '开始日期（北京时间 00:00）', endDate: '结束日期（含当天）', threshold: '活动期间累计充值门槛', currency: '充值币种（例如 CNY / USD）', rewardDays: '开通后有效天数', rewardGroup: '奖励订阅分组', selectGroup: '选择活动专用分组',
    frozen: '活动已开始，日期、门槛和奖励已固定。可以关闭暂停；更换规则请新建活动。',
    groupHint: '先创建活动专用订阅分组，设置每日、每周、每月额度或 Token 限额；不要绑定付费套餐。同币种启用活动的日期不能重叠。', manageGroups: '管理分组', quotaUnits: '额度', dailyLabel: '每日', weeklyLabel: '每周', monthlyLabel: '每月',
    period: '{start} 至 {end}（含当天，北京时间）· 每人限赠一次', granted: '订阅已自动开通', paused: '活动已暂停', upcoming: '活动尚未开始', pending: '已达标，正在自动开通', recharge: '去充值', remaining: '活动期间再充值 {amount}，自动开通奖励订阅', reward: '奖励：{name}，开通后有效 {days} 天',
    rules: '只累计活动期间成功充值的 {currency} 实付金额，退款会调减累计金额。达标后自动开通，无需领取；同一活动每人只赠送一次，不按月重置。有效期从实际开通开始；已有未过期的同组奖励订阅会续期，保留已用额度。',
    viewSubscription: '查看我的订阅', grantedAt: '开通时间：{time}（北京时间）', progress: '活动充值进度', retry: '重试',
    dailyMoney: '每日 {amount} 额度', weeklyMoney: '每周 {amount} 额度', monthlyMoney: '每月 {amount} 额度', dailyTokens: '每日 {amount} Tokens', weeklyTokens: '每周 {amount} Tokens', monthlyTokens: '每月 {amount} Tokens',
    report: '活动参与及开通记录', reportSummary: '参与 {total} 人 · 当前达标 {eligible} 人 · 已开通 {granted} 人', user: '用户', rechargeAmount: '有效充值金额', grantTime: '开通时间', subscriptionId: '订阅ID', notGranted: '尚未开通', empty: '活动暂无记录'
  }
}
