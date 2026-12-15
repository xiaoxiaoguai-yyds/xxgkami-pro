const { request } = require('../../utils/request')
Page({
  data: { userId: '', orders: [], loading: false },
  onLoad() {
    const user = wx.getStorageSync('userInfo')
    if (user && user.id) { this.setData({ userId: user.id }); this.load() }
  },
  onInput(e) { this.setData({ userId: e.detail.value }) },
  load() {
    if (!this.data.userId) { wx.showToast({ title: '请输入用户ID', icon: 'none' }); return }
    this.setData({ loading: true })
    request('/orders?userId=' + this.data.userId).then(res => {
      this.setData({ orders: Array.isArray(res) ? res : (res.data || []), loading: false })
    }).catch(() => this.setData({ loading: false }))
  }
})
