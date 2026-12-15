const { request } = require('../../utils/request')
Page({
  data: { settings: {}, loading: true },
  onShow() {
    request('/settings/all').then(res => {
      this.setData({ settings: res.data || {}, loading: false })
    }).catch(() => this.setData({ loading: false }))
  },
  goVerify() { wx.switchTab({ url: '/pages/verify/verify' }) },
  goOrders() { wx.switchTab({ url: '/pages/orders/orders' }) }
})
