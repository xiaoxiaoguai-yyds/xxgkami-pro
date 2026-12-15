const { request } = require('../../utils/request')
Page({
  data: { cardKey: '', deviceId: '', machineCode: '', result: null, loading: false },
  onLoad() {
    const device = wx.getStorageSync('deviceId') || 'wx-' + Date.now().toString(36)
    wx.setStorageSync('deviceId', device)
    this.setData({ deviceId: device })
  },
  onInput(e) { this.setData({ [e.currentTarget.dataset.field]: e.detail.value }) },
  verify() {
    if (!this.data.cardKey) { wx.showToast({ title: '请输入卡密', icon: 'none' }); return }
    this.setData({ loading: true, result: null })
    request('/cards/use', {
      method: 'POST',
      data: { card_key: this.data.cardKey.trim(), device_id: this.data.deviceId, machine_code: this.data.machineCode }
    }).then(res => {
      this.setData({ result: res, loading: false })
    }).catch(err => {
      this.setData({ result: { success: false, message: '网络错误：' + err.errMsg }, loading: false })
    })
  }
})
