(function () {
  "use strict";

  const STORAGE_KEYS = {
    currentUser: "shopgrid_current_user_v2",
    adminToken: "adminAuthToken",
    adminEmail: "adminEmail",
    theme: "shopgrid_theme_v1"
  };

  let productsCache = null;

  function safeParse(value, fallback) {
    if (!value) return fallback;
    try {
      return JSON.parse(value);
    } catch (_err) {
      return fallback;
    }
  }

  function normalizeEmail(email) {
    return String(email || "").trim().toLowerCase();
  }

  function userCartKey(email) {
    return "shopgrid_cart_" + normalizeEmail(email);
  }

  function toCurrency(num) {
    return "$" + Number(num || 0).toFixed(2);
  }

  function toSafeNumber(v, fallback) {
    const n = Number(v);
    return Number.isFinite(n) ? n : fallback;
  }

  function clearStoragePrefix(storage, prefix) {
    if (!storage || !prefix) return;
    const keys = [];
    for (let i = 0; i < storage.length; i += 1) {
      const key = storage.key(i);
      if (key && key.indexOf(prefix) === 0) {
        keys.push(key);
      }
    }
    keys.forEach((k) => storage.removeItem(k));
  }

  const Shop = {
    getTheme() {
      const saved = localStorage.getItem(STORAGE_KEYS.theme);
      if (saved === "light" || saved === "dark") {
        return saved;
      }
      return window.matchMedia && window.matchMedia("(prefers-color-scheme: dark)").matches ? "dark" : "light";
    },

    setTheme(theme) {
      const next = theme === "dark" ? "dark" : "light";
      document.documentElement.setAttribute("data-theme", next);
      localStorage.setItem(STORAGE_KEYS.theme, next);
      document.querySelectorAll("[data-theme-toggle]").forEach((btn) => {
        btn.textContent = next === "dark" ? "Light Theme" : "Dark Theme";
      });
      return next;
    },

    toggleTheme() {
      return this.setTheme(this.getTheme() === "dark" ? "light" : "dark");
    },

    initTheme() {
      this.setTheme(this.getTheme());
      document.querySelectorAll("[data-theme-toggle]").forEach((btn) => {
        btn.addEventListener("click", () => this.toggleTheme());
      });
    },

    getCurrentUser() {
      return safeParse(localStorage.getItem(STORAGE_KEYS.currentUser), null);
    },

    setCurrentUser(user) {
      localStorage.setItem(STORAGE_KEYS.currentUser, JSON.stringify(user));
    },

    clearCurrentUser() {
      localStorage.removeItem(STORAGE_KEYS.currentUser);
    },

    getAdminToken() {
      return localStorage.getItem(STORAGE_KEYS.adminToken) || "";
    },

    hasAdminSession() {
      return Boolean(this.getAdminToken());
    },

    logoutAll() {
      const user = this.getCurrentUser();
      if (user && user.email) {
        localStorage.removeItem(userCartKey(user.email));
      }
      localStorage.removeItem(STORAGE_KEYS.adminToken);
      localStorage.removeItem(STORAGE_KEYS.adminEmail);
      localStorage.removeItem("shopgrid_admin_token_v2");
      localStorage.removeItem("shopgrid_admin_email_v2");
      localStorage.removeItem("shopgrid_users_v2");
      this.clearCurrentUser();
      clearStoragePrefix(sessionStorage, "shopgrid_");
      productsCache = null;
    },

    async signup(name, email, password) {
      const cleanName = String(name || "").trim();
      const cleanEmail = normalizeEmail(email);
      const cleanPassword = String(password || "");

      if (!cleanName || !cleanEmail || cleanPassword.length < 4) {
        throw new Error("Provide valid name, email and password (min 4 characters).");
      }

      const res = await fetch("/api/auth/signup", {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({ name: cleanName, email: cleanEmail, password: cleanPassword })
      });

      const data = await res.json().catch(() => ({}));
      if (!res.ok) {
        throw new Error(data.error || "Sign up failed");
      }

      const user = {
        name: String(data.name || cleanName),
        email: String(data.email || cleanEmail)
      };
      this.setCurrentUser(user);
      localStorage.removeItem(STORAGE_KEYS.adminToken);
      localStorage.removeItem(STORAGE_KEYS.adminEmail);
      return user;
    },

    async login(email, password) {
      const cleanEmail = normalizeEmail(email);
      const cleanPassword = String(password || "");

      const res = await fetch("/api/auth/login", {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({ email: cleanEmail, password: cleanPassword })
      });

      const identity = await res.json().catch(() => ({}));
      if (!res.ok) {
        throw new Error(identity.error || "Invalid login credentials");
      }

      if (identity.role === "admin") {
        const adminRes = await fetch("/api/admin/login", {
          method: "POST",
          headers: { "Content-Type": "application/json" },
          body: JSON.stringify({ email: cleanEmail, password: cleanPassword })
        });

        const adminData = await adminRes.json().catch(() => ({}));
        if (!adminRes.ok) {
          throw new Error(adminData.error || "Admin login failed");
        }

        localStorage.setItem(STORAGE_KEYS.adminToken, adminData.token || "");
        localStorage.setItem(STORAGE_KEYS.adminEmail, adminData.email || cleanEmail);
        this.clearCurrentUser();
        return { role: "admin", email: adminData.email || cleanEmail };
      }

      const user = {
        name: String(identity.name || cleanEmail.split("@")[0] || "User"),
        email: String(identity.email || cleanEmail)
      };
      this.setCurrentUser(user);
      localStorage.removeItem(STORAGE_KEYS.adminToken);
      localStorage.removeItem(STORAGE_KEYS.adminEmail);
      return { role: "user", email: user.email };
    },

    requireUserPage() {
      const user = this.getCurrentUser();
      if (!user) {
        window.location.href = "/";
        return null;
      }
      return user;
    },

    blockAdminFromUserPages() {
      if (this.hasAdminSession() && !this.getCurrentUser()) {
        window.location.href = "/admin";
      }
    },

    async fetchProducts() {
      if (productsCache && productsCache.length) {
        return productsCache;
      }

      const res = await fetch("https://dummyjson.com/products?limit=194");
      if (!res.ok) throw new Error("Unable to load product catalog");

      const data = await res.json();
      productsCache = (data.products || []).map((p) => ({
        id: toSafeNumber(p.id, 0),
        title: p.title || "Untitled",
        description: p.description || "No description",
        category: p.category || "misc",
        brand: p.brand || "Generic",
        price: toSafeNumber(p.price, 0),
        rating: toSafeNumber(p.rating, 0),
        stock: toSafeNumber(p.stock, 0),
        thumbnail: p.thumbnail || "",
        images: Array.isArray(p.images) ? p.images : [],
        discountPercentage: toSafeNumber(p.discountPercentage, 0)
      }));
      return productsCache;
    },

    getCachedProducts() {
      return productsCache || [];
    },

    getProductById(productId) {
      const pid = Number(productId);
      return this.getCachedProducts().find((p) => p.id === pid) || null;
    },

    getCategories() {
      return Array.from(new Set(this.getCachedProducts().map((p) => p.category))).sort();
    },

    getCart() {
      const user = this.getCurrentUser();
      if (!user) return [];
      return safeParse(localStorage.getItem(userCartKey(user.email)), []);
    },

    setCart(items) {
      const user = this.getCurrentUser();
      if (!user) return;
      localStorage.setItem(userCartKey(user.email), JSON.stringify(items));
    },

    cartCount() {
      return this.getCart().reduce((acc, it) => acc + Number(it.qty || 0), 0);
    },

    addToCart(productId, qty) {
      const quantity = Math.max(1, Number(qty || 1));
      const cart = this.getCart();
      const existing = cart.find((c) => Number(c.productId) === Number(productId));
      if (existing) {
        existing.qty += quantity;
      } else {
        cart.push({ productId: Number(productId), qty: quantity });
      }
      this.setCart(cart);
    },

    updateCartQty(productId, qty) {
      const q = Math.max(1, Number(qty || 1));
      const cart = this.getCart();
      const row = cart.find((c) => Number(c.productId) === Number(productId));
      if (!row) return;
      row.qty = q;
      this.setCart(cart);
    },

    removeCartItem(productId) {
      const cart = this.getCart().filter((c) => Number(c.productId) !== Number(productId));
      this.setCart(cart);
    },

    clearCart() {
      this.setCart([]);
    },

    computeInvoice(couponCode) {
      const coupons = {
        SAVE10: { percent: 10 },
        SAVE20: { percent: 20 },
        FREESHIP: { percent: 0, freeShip: true }
      };

      const cart = this.getCart();
      const lines = cart
        .map((item) => {
          const product = this.getProductById(item.productId);
          if (!product) return null;
          const qty = Number(item.qty || 0);
          const lineTotal = product.price * qty;
          return { item, product, qty, lineTotal };
        })
        .filter(Boolean);

      const subtotal = lines.reduce((acc, r) => acc + r.lineTotal, 0);
      const normalizedCoupon = String(couponCode || "").trim().toUpperCase();
      const coupon = coupons[normalizedCoupon] || { percent: 0, freeShip: false };
      const discount = subtotal * ((coupon.percent || 0) / 100);
      const taxable = Math.max(subtotal - discount, 0);
      const tax = taxable * 0.08;
      const shipping = coupon.freeShip || taxable >= 250 ? 0 : 12;
      const total = taxable + tax + shipping;

      return {
        lines,
        couponCode: normalizedCoupon,
        subtotal,
        discount,
        tax,
        shipping,
        total
      };
    },

    async placeOrderFromCart(priority, couponCode) {
      const user = this.getCurrentUser();
      if (!user) throw new Error("Login required");

      const invoice = this.computeInvoice(couponCode);
      if (!invoice.lines.length) {
        throw new Error("Your cart is empty");
      }

      let created = 0;
      for (const line of invoice.lines) {
        const body = {
          customer_name: user.name,
          customer_email: user.email,
          product_name: line.product.title,
          quantity: line.qty,
          priority: Number(priority || 3),
          payload: {
            source: "checkout",
            category: line.product.category,
            unit_price: line.product.price,
            line_total: line.lineTotal,
            coupon: invoice.couponCode || "NONE"
          }
        };

        const res = await fetch("/api/orders", {
          method: "POST",
          headers: { "Content-Type": "application/json" },
          body: JSON.stringify(body)
        });

        if (!res.ok) {
          const txt = await res.text();
          throw new Error("Checkout failed: " + txt);
        }
        created += 1;
      }

      this.clearCart();
      return { created, invoice };
    },

    async fetchOrdersForCurrentUser() {
      const user = this.getCurrentUser();
      if (!user) return [];
      const res = await fetch("/api/orders?email=" + encodeURIComponent(user.email));
      if (!res.ok) throw new Error("Unable to fetch orders");
      return res.json();
    },

    orderProgress(status) {
      switch (String(status || "")) {
        case "Completed":
          return 100;
        case "Running":
          return 62;
        case "Failed":
          return 100;
        default:
          return 25;
      }
    },

    toCurrency
  };

  Shop.initTheme();
  window.Shop = Shop;
})();
