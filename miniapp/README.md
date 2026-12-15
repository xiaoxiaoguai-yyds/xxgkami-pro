# XXG KAMI 微信小程序

这是卡密系统的微信小程序客户端，直接调用 Go 后端 API。

## 使用

1. 用微信开发者工具导入本目录。
2. 修改 `app.js` 中的 `apiBase` 为你的后端地址（必须 HTTPS）。
3. 在小程序后台「开发设置 → 服务器域名」中添加该域名。
4. 如需登录能力，可在 `pages/orders/orders.js` 中接入 `/api/auth/user/login` 并保存 token。

## 页面

- 首页：展示站点信息与联系方式
- 卡密验证：输入卡密/机器码，调用 `POST /api/cards/use`
- 我的订单：按用户 ID 查询订单
