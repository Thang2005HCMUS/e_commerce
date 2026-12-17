import { useCallback, useEffect, useState } from 'react'

interface User {
  id: string
  email: string
  full_name: string
  role: string
}

interface Product {
  id: string
  name: string
  category: string
  description: string
  price: number
  stock: number
}

interface CartItem {
  product_id: string
  product_name: string
  unit_price: number
  quantity: number
}

interface Order {
  id: string
  status: string
  total_amount: number
  created_at: string
}

const formatVND = (n: number) =>
  new Intl.NumberFormat('vi-VN', { style: 'currency', currency: 'VND' }).format(n)

export default function App() {
  const [gatewayOk, setGatewayOk] = useState(false)
  const [token, setToken] = useState<string>(() => localStorage.getItem('token') || '')
  const [user, setUser] = useState<User | null>(() => {
    const raw = localStorage.getItem('user')
    return raw ? JSON.parse(raw) : null
  })

  // Auth form
  const [authMode, setAuthMode] = useState<'login' | 'register'>('register')
  const [email, setEmail] = useState('thang@example.com')
  const [password, setPassword] = useState('123456')
  const [fullName, setFullName] = useState('Thắng Đoàn')

  // Products, Cart, Orders
  const [products, setProducts] = useState<Product[]>([])
  const [searchQ, setSearchQ] = useState('')
  const [newProdName, setNewProdName] = useState('')
  const [newProdPrice, setNewProdPrice] = useState('500000')
  const [newProdStock, setNewProdStock] = useState('10')

  const [cart, setCart] = useState<CartItem[]>([])
  const [orders, setOrders] = useState<Order[]>([])
  const [message, setMessage] = useState<{ type: 'ok' | 'err'; text: string } | null>(null)

  const notify = (type: 'ok' | 'err', text: string) => {
    setMessage({ type, text })
  }

  const fetchProducts = useCallback(async (q = '') => {
    try {
      const url = q ? `/api/v1/products?q=${encodeURIComponent(q)}` : '/api/v1/products'
      const res = await fetch(url)
      if (res.ok) setProducts(await res.json())
    } catch {
      /* ignore */
    }
  }, [])

  const fetchCartAndOrders = useCallback(async () => {
    if (!token) {
      setCart([])
      setOrders([])
      return
    }
    const headers = { Authorization: `Bearer ${token}` }
    const [cartRes, ordersRes] = await Promise.all([
      fetch('/api/v1/cart', { headers }),
      fetch('/api/v1/orders', { headers }),
    ])
    if (cartRes.ok) setCart(await cartRes.json())
    if (ordersRes.ok) setOrders(await ordersRes.json())
  }, [token])

  useEffect(() => {
    fetch('/api/health')
      .then((r) => setGatewayOk(r.ok))
      .catch(() => setGatewayOk(false))
    fetchProducts()
  }, [fetchProducts])

  useEffect(() => {
    fetchCartAndOrders()
  }, [fetchCartAndOrders])

  const handleAuth = async (e: React.FormEvent) => {
    e.preventDefault()
    const endpoint = authMode === 'register' ? '/api/v1/auth/register' : '/api/v1/auth/login'
    const payload =
      authMode === 'register' ? { email, password, full_name: fullName } : { email, password }

    const res = await fetch(endpoint, {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify(payload),
    })
    const data = await res.json()
    if (!res.ok) {
      notify('err', data.error || 'Auth failed')
      return
    }
    localStorage.setItem('token', data.token)
    localStorage.setItem('user', JSON.stringify(data.user))
    setToken(data.token)
    setUser(data.user)
    notify('ok', `Đăng nhập thành công: ${data.user.email}`)
  }

  const handleLogout = () => {
    localStorage.removeItem('token')
    localStorage.removeItem('user')
    setToken('')
    setUser(null)
    notify('ok', 'Đã đăng xuất')
  }

  const handleCreateProduct = async (e: React.FormEvent) => {
    e.preventDefault()
    if (!newProdName.trim()) return
    const res = await fetch('/api/v1/products', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({
        name: newProdName,
        category: 'Custom',
        description: 'Sản phẩm thêm từ UI',
        price: Number(newProdPrice) || 0,
        stock: Number(newProdStock) || 0,
      }),
    })
    if (res.ok) {
      setNewProdName('')
      fetchProducts(searchQ)
      notify('ok', 'Đã thêm sản phẩm mới vào MongoDB')
    } else {
      const err = await res.json()
      notify('err', err.error || 'Không thể thêm sản phẩm')
    }
  }

  const handleAddToCart = async (p: Product) => {
    if (!token) {
      notify('err', 'Hãy đăng nhập/đăng ký trước khi thêm vào giỏ hàng')
      return
    }
    const res = await fetch('/api/v1/cart', {
      method: 'POST',
      headers: {
        'Content-Type': 'application/json',
        Authorization: `Bearer ${token}`,
      },
      body: JSON.stringify({
        product_id: p.id,
        product_name: p.name,
        unit_price: p.price,
        quantity: 1,
      }),
    })
    if (res.ok) {
      setCart(await res.json())
      notify('ok', `Đã thêm "${p.name}" vào giỏ (Redis)`)
    }
  }

  const handleClearCart = async () => {
    const res = await fetch('/api/v1/cart', {
      method: 'DELETE',
      headers: { Authorization: `Bearer ${token}` },
    })
    if (res.ok) setCart([])
  }

  const handleCheckout = async () => {
    if (!token || !user || cart.length === 0) return
    const res = await fetch('/api/v1/orders', {
      method: 'POST',
      headers: {
        'Content-Type': 'application/json',
        Authorization: `Bearer ${token}`,
      },
      body: JSON.stringify({
        user_email: user.email,
        items: cart,
      }),
    })
    const data = await res.json()
    if (!res.ok) {
      notify('err', data.error || 'Đặt hàng thất bại')
      return
    }
    notify('ok', `Đặt hàng thành công (#${data.id.slice(0, 8)}) — Đã trừ kho & gửi event Kafka!`)
    await Promise.all([fetchProducts(searchQ), fetchCartAndOrders()])
  }

  const handlePayOrder = async (order: Order) => {
    if (!token || !user) return
    const res = await fetch('/api/v1/payments', {
      method: 'POST',
      headers: {
        'Content-Type': 'application/json',
        Authorization: `Bearer ${token}`,
      },
      body: JSON.stringify({
        order_id: order.id,
        idempotency_key: `pay-${order.id}`,
        amount: order.total_amount,
        provider: 'mock-vnpay',
        user_email: user.email,
      }),
    })
    const data = await res.json()
    if (!res.ok) {
      notify('err', data.error || 'Thanh toán thất bại')
      return
    }
    notify('ok', `Thanh toán thành công (#${data.id.slice(0, 8)}) — Kiểm tra email tại Mailpit (:8025)!`)
    await fetchCartAndOrders()
  }

  const cartTotal = cart.reduce((sum, item) => sum + item.unit_price * item.quantity, 0)

  return (
    <div className="min-h-screen bg-gray-50 text-gray-900">
      {/* Header */}
      <header className="bg-white border-b border-gray-200 px-6 py-4 flex flex-wrap items-center justify-between gap-4">
        <div className="flex items-center gap-3">
          <h1 className="text-xl font-bold">E-Commerce Microservices</h1>
          <span
            className={`text-xs px-2.5 py-1 rounded-full font-medium ${
              gatewayOk ? 'bg-green-100 text-green-700' : 'bg-red-100 text-red-700'
            }`}
          >
            Gateway: {gatewayOk ? 'Online' : 'Offline'}
          </span>
        </div>
        <div className="flex flex-wrap items-center gap-3 text-xs">
          <a href="http://localhost:8025" target="_blank" rel="noreferrer" className="text-blue-600 hover:underline">
            Mailpit (:8025)
          </a>
          <a href="http://localhost:8085" target="_blank" rel="noreferrer" className="text-blue-600 hover:underline">
            Kafka UI (:8085)
          </a>
          <a href="http://localhost:3000" target="_blank" rel="noreferrer" className="text-blue-600 hover:underline">
            Grafana (:3000)
          </a>
          <a href="http://localhost:16686" target="_blank" rel="noreferrer" className="text-blue-600 hover:underline">
            Jaeger (:16686)
          </a>
        </div>
      </header>

      <main className="max-w-7xl mx-auto p-6 space-y-6">
        {message && (
          <div
            className={`p-3 rounded-lg text-sm flex justify-between items-center ${
              message.type === 'ok'
                ? 'bg-emerald-50 text-emerald-800 border border-emerald-200'
                : 'bg-red-50 text-red-800 border border-red-200'
            }`}
          >
            <span>{message.text}</span>
            <button onClick={() => setMessage(null)} className="font-bold px-2">
              ×
            </button>
          </div>
        )}

        {/* Auth Panel */}
        <section className="bg-white p-4 rounded-xl border border-gray-200">
          {user ? (
            <div className="flex flex-wrap items-center justify-between gap-4">
              <div className="text-sm">
                Đang đăng nhập: <span className="font-semibold">{user.full_name}</span> ({user.email})
              </div>
              <button
                onClick={handleLogout}
                className="px-3 py-1.5 text-sm bg-gray-100 hover:bg-gray-200 rounded-lg"
              >
                Đăng xuất
              </button>
            </div>
          ) : (
            <form onSubmit={handleAuth} className="flex flex-wrap items-end gap-3">
              <div>
                <label className="block text-xs text-gray-500 mb-1">Chế độ</label>
                <select
                  value={authMode}
                  onChange={(e) => setAuthMode(e.target.value as 'login' | 'register')}
                  className="border rounded-lg px-3 py-1.5 text-sm"
                >
                  <option value="register">Đăng ký</option>
                  <option value="login">Đăng nhập</option>
                </select>
              </div>
              {authMode === 'register' && (
                <div>
                  <label className="block text-xs text-gray-500 mb-1">Họ tên</label>
                  <input
                    value={fullName}
                    onChange={(e) => setFullName(e.target.value)}
                    className="border rounded-lg px-3 py-1.5 text-sm"
                    required
                  />
                </div>
              )}
              <div>
                <label className="block text-xs text-gray-500 mb-1">Email</label>
                <input
                  type="email"
                  value={email}
                  onChange={(e) => setEmail(e.target.value)}
                  className="border rounded-lg px-3 py-1.5 text-sm"
                  required
                />
              </div>
              <div>
                <label className="block text-xs text-gray-500 mb-1">Mật khẩu</label>
                <input
                  type="password"
                  value={password}
                  onChange={(e) => setPassword(e.target.value)}
                  className="border rounded-lg px-3 py-1.5 text-sm"
                  required
                />
              </div>
              <button
                type="submit"
                className="bg-blue-600 hover:bg-blue-700 text-white px-4 py-1.5 rounded-lg text-sm font-medium"
              >
                {authMode === 'register' ? 'Đăng ký & Lấy JWT' : 'Đăng nhập'}
              </button>
            </form>
          )}
        </section>

        <div className="grid grid-cols-1 lg:grid-cols-3 gap-6">
          {/* Products Column */}
          <section className="lg:col-span-2 space-y-4">
            <div className="bg-white p-4 rounded-xl border border-gray-200 space-y-4">
              <div className="flex flex-wrap items-center justify-between gap-3">
                <h2 className="font-semibold text-lg">Sản phẩm (MongoDB)</h2>
                <div className="flex gap-2">
                  <input
                    placeholder="Tìm tên sản phẩm..."
                    value={searchQ}
                    onChange={(e) => setSearchQ(e.target.value)}
                    className="border rounded-lg px-3 py-1.5 text-sm"
                  />
                  <button
                    onClick={() => fetchProducts(searchQ)}
                    className="px-3 py-1.5 bg-gray-100 hover:bg-gray-200 rounded-lg text-sm"
                  >
                    Tìm
                  </button>
                </div>
              </div>

              {/* Add Product */}
              <form onSubmit={handleCreateProduct} className="flex flex-wrap gap-2 pt-2 border-t">
                <input
                  placeholder="Tên SP mới..."
                  value={newProdName}
                  onChange={(e) => setNewProdName(e.target.value)}
                  className="border rounded-lg px-3 py-1.5 text-sm flex-1 min-w-[160px]"
                />
                <input
                  type="number"
                  placeholder="Giá"
                  value={newProdPrice}
                  onChange={(e) => setNewProdPrice(e.target.value)}
                  className="border rounded-lg px-3 py-1.5 text-sm w-28"
                />
                <input
                  type="number"
                  placeholder="Tồn kho"
                  value={newProdStock}
                  onChange={(e) => setNewProdStock(e.target.value)}
                  className="border rounded-lg px-3 py-1.5 text-sm w-24"
                />
                <button
                  type="submit"
                  className="bg-gray-900 hover:bg-gray-800 text-white px-3 py-1.5 rounded-lg text-sm"
                >
                  + Thêm SP
                </button>
              </form>

              {/* Product List */}
              <div className="grid grid-cols-1 sm:grid-cols-2 gap-3">
                {products.map((p) => (
                  <div key={p.id} className="border rounded-xl p-4 flex flex-col justify-between gap-3">
                    <div>
                      <div className="flex justify-between items-start gap-2">
                        <h3 className="font-semibold">{p.name}</h3>
                        <span className="text-xs bg-gray-100 px-2 py-0.5 rounded">{p.category}</span>
                      </div>
                      <p className="text-xs text-gray-500 mt-1">{p.description}</p>
                    </div>
                    <div className="flex items-center justify-between pt-2 border-t">
                      <div>
                        <div className="font-bold text-blue-600">{formatVND(p.price)}</div>
                        <div className="text-xs text-gray-500">Tồn kho: {p.stock}</div>
                      </div>
                      <button
                        disabled={p.stock <= 0}
                        onClick={() => handleAddToCart(p)}
                        className="px-3 py-1.5 bg-blue-600 hover:bg-blue-700 disabled:bg-gray-300 text-white rounded-lg text-xs font-medium"
                      >
                        {p.stock > 0 ? '+ Giỏ hàng' : 'Hết hàng'}
                      </button>
                    </div>
                  </div>
                ))}
              </div>
            </div>
          </section>

          {/* Cart & Orders Column */}
          <section className="space-y-4">
            {/* Cart */}
            <div className="bg-white p-4 rounded-xl border border-gray-200 space-y-3">
              <div className="flex justify-between items-center">
                <h2 className="font-semibold">Giỏ hàng (Redis)</h2>
                {cart.length > 0 && (
                  <button onClick={handleClearCart} className="text-xs text-red-600 hover:underline">
                    Xóa hết
                  </button>
                )}
              </div>
              {cart.length === 0 ? (
                <p className="text-sm text-gray-500">Chưa có sản phẩm nào.</p>
              ) : (
                <>
                  <ul className="divide-y text-sm">
                    {cart.map((item) => (
                      <li key={item.product_id} className="py-2 flex justify-between">
                        <span>
                          {item.product_name} × {item.quantity}
                        </span>
                        <span className="font-medium">{formatVND(item.unit_price * item.quantity)}</span>
                      </li>
                    ))}
                  </ul>
                  <div className="pt-2 border-t flex justify-between font-bold text-sm">
                    <span>Tổng cộng:</span>
                    <span>{formatVND(cartTotal)}</span>
                  </div>
                  <button
                    onClick={handleCheckout}
                    className="w-full bg-emerald-600 hover:bg-emerald-700 text-white py-2 rounded-lg text-sm font-medium"
                  >
                    Đặt hàng (Trừ kho + Kafka)
                  </button>
                </>
              )}
            </div>

            {/* Orders */}
            <div className="bg-white p-4 rounded-xl border border-gray-200 space-y-3">
              <h2 className="font-semibold">Đơn hàng (PostgreSQL)</h2>
              {orders.length === 0 ? (
                <p className="text-sm text-gray-500">Chưa có đơn hàng nào.</p>
              ) : (
                <ul className="space-y-2">
                  {orders.map((o) => (
                    <li key={o.id} className="border rounded-lg p-3 text-sm space-y-2">
                      <div className="flex justify-between items-center">
                        <span className="font-mono text-xs text-gray-500">#{o.id.slice(0, 8)}</span>
                        <span
                          className={`text-xs px-2 py-0.5 rounded-full font-medium ${
                            o.status === 'paid'
                              ? 'bg-green-100 text-green-700'
                              : 'bg-amber-100 text-amber-700'
                          }`}
                        >
                          {o.status}
                        </span>
                      </div>
                      <div className="flex justify-between items-center">
                        <span className="font-bold">{formatVND(o.total_amount)}</span>
                        {o.status !== 'paid' && (
                          <button
                            onClick={() => handlePayOrder(o)}
                            className="px-3 py-1 bg-blue-600 hover:bg-blue-700 text-white rounded text-xs font-medium"
                          >
                            Thanh toán
                          </button>
                        )}
                      </div>
                    </li>
                  ))}
                </ul>
              )}
            </div>
          </section>
        </div>
      </main>
    </div>
  )
}
