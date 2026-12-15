App({
  globalData: {
    // 修改为你的 Go 后端地址；生产环境必须使用 HTTPS 并在小程序后台配置域名
    apiBase: 'https://kami.example.com/api',
    userInfo: null,
    token: ''
  },
  onLaunch() {
    const token = wx.getStorageSync('token')
    const userInfo = wx.getStorageSync('userInfo')
    if (token) this.globalData.token = token
    if (userInfo) this.globalData.userInfo = userInfo
  }
})
