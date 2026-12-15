const request = (path, options = {}) => {
  const app = getApp()
  return new Promise((resolve, reject) => {
    wx.request({
      url: app.globalData.apiBase + path,
      method: options.method || 'GET',
      data: options.data || {},
      header: Object.assign({ 'Content-Type': 'application/json' }, app.globalData.token ? { Authorization: 'Bearer ' + app.globalData.token } : {}),
      success: (res) => resolve(res.data),
      fail: (err) => reject(err)
    })
  })
}
module.exports = { request }
