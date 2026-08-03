/**
 * Express-style web application with user management, authentication, and API endpoints.
 */

const crypto = require('crypto');

// --- Enums and Constants ---

const UserRole = Object.freeze({
  ADMIN: 'admin',
  EDITOR: 'editor',
  VIEWER: 'viewer',
});

const Permissions = Object.freeze({
  [UserRole.ADMIN]: ['read', 'write', 'delete', 'admin'],
  [UserRole.EDITOR]: ['read', 'write'],
  [UserRole.VIEWER]: ['read'],
});

const RATE_LIMIT_WINDOW = 60 * 1000;
const RATE_LIMIT_MAX = 100;

// --- Data Classes ---

class User {
  constructor(id, username, email, role) {
    this.id = id;
    this.username = username;
    this.email = email;
    this.role = role;
    this.createdAt = new Date();
    this.lastLogin = null;
    this.isActive = true;
  }

  toDict() {
    return {
      id: this.id,
      username: this.username,
      email: this.email,
      role: this.role,
      createdAt: this.createdAt.toISOString(),
      lastLogin: this.lastLogin ? this.lastLogin.toISOString() : null,
      isActive: this.isActive,
    };
  }

  hasPermission(permission) {
    const perms = Permissions[this.role] || [];
    return perms.includes(permission);
  }
}

class Post {
  constructor(id, title, content, authorId, tags = []) {
    this.id = id;
    this.title = title;
    this.content = content;
    this.authorId = authorId;
    this.tags = tags;
    this.createdAt = new Date();
    this.updatedAt = null;
    this.isPublished = false;
  }

  toDict() {
    return {
      id: this.id,
      title: this.title,
      content: this.content,
      authorId: this.authorId,
      tags: this.tags,
      createdAt: this.createdAt.toISOString(),
      updatedAt: this.updatedAt ? this.updatedAt.toISOString() : null,
      isPublished: this.isPublished,
    };
  }
}

// --- Database ---

class Database {
  constructor() {
    this._users = new Map();
    this._posts = new Map();
    this._nextUserId = 1;
    this._nextPostId = 1;
  }

  createUser(username, email, role) {
    const user = new User(this._nextUserId++, username, email, role);
    this._users.set(user.id, user);
    console.log(`Created user: ${username} (id=${user.id})`);
    return user;
  }

  getUser(userId) {
    return this._users.get(userId) || null;
  }

  getUserByUsername(username) {
    for (const user of this._users.values()) {
      if (user.username === username) return user;
    }
    return null;
  }

  updateUser(userId, updates) {
    const user = this._users.get(userId);
    if (!user) return null;
    Object.assign(user, updates);
    return user;
  }

  deleteUser(userId) {
    if (this._users.has(userId)) {
      this._users.delete(userId);
      console.log(`Deleted user id=${userId}`);
      return true;
    }
    return false;
  }

  listUsers(activeOnly = false) {
    let users = Array.from(this._users.values());
    if (activeOnly) users = users.filter((u) => u.isActive);
    return users.sort((a, b) => a.id - b.id);
  }

  createPost(title, content, authorId, tags = []) {
    const post = new Post(this._nextPostId++, title, content, authorId, tags);
    this._posts.set(post.id, post);
    console.log(`Created post: ${title} (id=${post.id})`);
    return post;
  }

  getPost(postId) {
    return this._posts.get(postId) || null;
  }

  listPosts(authorId = null, publishedOnly = false) {
    let posts = Array.from(this._posts.values());
    if (authorId !== null) posts = posts.filter((p) => p.authorId === authorId);
    if (publishedOnly) posts = posts.filter((p) => p.isPublished);
    return posts.sort((a, b) => b.createdAt - a.createdAt);
  }

  searchPosts(query) {
    const q = query.toLowerCase();
    return Array.from(this._posts.values()).filter(
      (p) =>
        p.title.toLowerCase().includes(q) ||
        p.content.toLowerCase().includes(q) ||
        p.tags.some((t) => t.toLowerCase().includes(q))
    );
  }
}

// --- Auth Manager ---

class AuthManager {
  constructor(db, secretKey = 'dev-secret') {
    this._db = db;
    this._secretKey = secretKey;
    this._sessions = new Map();
    this._resetTokens = new Map();
  }

  _hashPassword(password) {
    return crypto
      .createHash('sha256')
      .update(`${this._secretKey}:${password}`)
      .digest('hex');
  }

  login(username, password) {
    const user = this._db.getUserByUsername(username);
    if (!user || !user.isActive) {
      console.warn(`Login failed for user: ${username}`);
      return null;
    }
    const token = this._hashPassword(`${username}:${Date.now()}`);
    this._sessions.set(token, user.id);
    this._db.updateUser(user.id, { lastLogin: new Date() });
    console.log(`User ${username} logged in`);
    return token;
  }

  logout(token) {
    return this._sessions.delete(token);
  }

  getCurrentUser(token) {
    const userId = this._sessions.get(token);
    if (!userId) return null;
    return this._db.getUser(userId);
  }

  generateResetToken(userId) {
    const user = this._db.getUser(userId);
    if (!user) return null;
    const token = this._hashPassword(`reset:${userId}:${Date.now()}`);
    this._resetTokens.set(token, {
      userId,
      expiresAt: Date.now() + 3600 * 1000,
    });
    return token;
  }

  useResetToken(token, newPassword) {
    const data = this._resetTokens.get(token);
    if (!data) return false;
    this._resetTokens.delete(token);
    if (Date.now() > data.expiresAt) {
      console.warn(`Reset token expired for user id=${data.userId}`);
      return false;
    }
    console.log(`Password reset for user id=${data.userId}`);
    return true;
  }
}

// --- Rate Limiter ---

class RateLimiter {
  constructor(maxRequests = RATE_LIMIT_MAX, windowMs = RATE_LIMIT_WINDOW) {
    this._maxRequests = maxRequests;
    this._windowMs = windowMs;
    this._requests = new Map();
  }

  check(userId) {
    const now = Date.now();
    const cutoff = now - this._windowMs;
    if (!this._requests.has(userId)) this._requests.set(userId, []);
    const reqs = this._requests.get(userId);
    this._requests.set(
      userId,
      reqs.filter((t) => t > cutoff)
    );
    if (this._requests.get(userId).length >= this._maxRequests) return false;
    this._requests.get(userId).push(now);
    return true;
  }

  getRemaining(userId) {
    const now = Date.now();
    const cutoff = now - this._windowMs;
    const reqs = this._requests.get(userId) || [];
    const recent = reqs.filter((t) => t > cutoff);
    return Math.max(0, this._maxRequests - recent.length);
  }
}

// --- API Router ---

class APIRouter {
  constructor() {
    this._routes = new Map();
  }

  register(method, path, handler) {
    this._routes.set(`${method.toUpperCase()} ${path}`, handler);
  }

  get(path, handler) {
    this.register('GET', path, handler);
  }

  post(path, handler) {
    this.register('POST', path, handler);
  }

  put(path, handler) {
    this.register('PUT', path, handler);
  }

  delete(path, handler) {
    this.register('DELETE', path, handler);
  }

  handle(method, path, ...args) {
    const key = `${method.toUpperCase()} ${path}`;
    const handler = this._routes.get(key);
    if (!handler) return { error: 'not found', status: 404 };
    return handler(...args);
  }
}

// --- Decorators / Middleware ---

function requireAuth(handler) {
  return function (req, ...args) {
    if (!req.token) return { error: 'authentication required', status: 401 };
    return handler(req, ...args);
  };
}

function requirePermission(permission) {
  return function (handler) {
    return function (req, ...args) {
      const user = req.user;
      if (!user || !user.hasPermission(permission)) {
        return { error: `permission '${permission}' required`, status: 403 };
      }
      return handler(req, ...args);
    };
  };
}

// --- Services ---

class UserService {
  constructor(db, auth) {
    this._db = db;
    this._auth = auth;
  }

  register(username, email, password) {
    const existing = this._db.getUserByUsername(username);
    if (existing) throw new Error(`Username '${username}' already taken`);
    if (!this._validateEmail(email)) throw new Error(`Invalid email: ${email}`);
    const user = this._db.createUser(username, email, UserRole.VIEWER);
    const token = this._auth.login(username, password);
    return { user, token };
  }

  getProfile(userId) {
    const user = this._db.getUser(userId);
    if (!user) return null;
    const profile = user.toDict();
    const posts = this._db.listPosts(userId);
    profile.postCount = posts.length;
    return profile;
  }

  updateProfile(userId, updates = {}) {
    const user = this._db.getUser(userId);
    if (!user) throw new Error(`User not found: ${userId}`);
    if (updates.username) {
      const existing = this._db.getUserByUsername(updates.username);
      if (existing && existing.id !== userId) {
        throw new Error(`Username '${updates.username}' already taken`);
      }
    }
    if (updates.email && !this._validateEmail(updates.email)) {
      throw new Error(`Invalid email: ${updates.email}`);
    }
    return this._db.updateUser(userId, updates);
  }

  deactivateUser(userId) {
    const user = this._db.getUser(userId);
    if (!user) return false;
    this._db.updateUser(userId, { isActive: false });
    console.log(`Deactivated user: ${user.username}`);
    return true;
  }

  _validateEmail(email) {
    return /^[a-zA-Z0-9._%+-]+@[a-zA-Z0-9.-]+\.[a-zA-Z]{2,}$/.test(email);
  }
}

class PostService {
  constructor(db) {
    this._db = db;
  }

  create(title, content, authorId, tags = []) {
    if (!title.trim()) throw new Error('Title cannot be empty');
    if (!content.trim()) throw new Error('Content cannot be empty');
    const sanitized = tags.map((t) => this._sanitizeTag(t));
    return this._db.createPost(title.trim(), content.trim(), authorId, sanitized);
  }

  publish(postId, authorId) {
    const post = this._db.getPost(postId);
    if (!post) return null;
    if (post.authorId !== authorId) throw new Error('Only the author can publish');
    this._db.updatePost(postId, { isPublished: true, updatedAt: new Date() });
    return this._db.getPost(postId);
  }

  getFeed(limit = 20, offset = 0) {
    const posts = this._db.listPosts(null, true);
    return posts.slice(offset, offset + limit);
  }

  getUserFeed(userId, limit = 20) {
    return this._db.listPosts(userId).slice(0, limit);
  }

  search(query) {
    return this._db.searchPosts(query);
  }

  getPostDetails(postId) {
    const post = this._db.getPost(postId);
    if (!post) return null;
    const author = this._db.getUser(post.authorId);
    const result = post.toDict();
    result.author = author ? author.toDict() : null;
    result.wordCount = post.content.split(/\s+/).length;
    result.readingTimeMinutes = Math.max(1, Math.floor(result.wordCount / 200));
    return result;
  }

  _sanitizeTag(tag) {
    return tag.toLowerCase().trim().replace(/[^a-z0-9-]/g, '');
  }
}

// --- Application ---

class Application {
  constructor() {
    this.db = new Database();
    this.auth = new AuthManager(this.db);
    this.userService = new UserService(this.db, this.auth);
    this.postService = new PostService(this.db);
    this.rateLimiter = new RateLimiter();
    this.router = new APIRouter();
    this._setupRoutes();
  }

  _setupRoutes() {
    this.router.get('/users', this._listUsers.bind(this));
    this.router.get('/users/:id', this._getUser.bind(this));
    this.router.post('/users', this._createUser.bind(this));
    this.router.get('/posts', this._listPosts.bind(this));
    this.router.get('/posts/:id', this._getPost.bind(this));
    this.router.post('/posts', this._createPost.bind(this));
    this.router.post('/posts/:id/publish', this._publishPost.bind(this));
    this.router.get('/search', this._search.bind(this));
  }

  _listUsers() {
    const users = this.db.listUsers(true);
    return { users: users.map((u) => u.toDict()) };
  }

  _getUser(userId) {
    const profile = this.userService.getProfile(userId);
    if (!profile) return { error: 'user not found', status: 404 };
    return profile;
  }

  _createUser(data) {
    try {
      const { user, token } = this.userService.register(
        data.username,
        data.email,
        data.password
      );
      return { user: user.toDict(), token };
    } catch (e) {
      return { error: e.message, status: 400 };
    }
  }

  _listPosts() {
    const posts = this.postService.getFeed();
    return { posts: posts.map((p) => p.toDict()) };
  }

  _getPost(postId) {
    const details = this.postService.getPostDetails(postId);
    if (!details) return { error: 'post not found', status: 404 };
    return details;
  }

  _createPost(data, user) {
    if (!user) return { error: 'authentication required', status: 401 };
    try {
      const post = this.postService.create(data.title, data.content, user.id, data.tags);
      return post.toDict();
    } catch (e) {
      return { error: e.message, status: 400 };
    }
  }

  _publishPost(postId, user) {
    if (!user) return { error: 'authentication required', status: 401 };
    const post = this.postService.publish(postId, user.id);
    if (!post) return { error: 'post not found', status: 404 };
    return post.toDict();
  }

  _search(query) {
    const posts = this.postService.search(query);
    return { posts: posts.map((p) => p.toDict()), count: posts.length };
  }

  handleRequest(method, path, options = {}) {
    const { userId } = options;
    if (userId && !this.rateLimiter.check(userId)) {
      const remaining = this.rateLimiter.getRemaining(userId);
      return { error: 'rate limit exceeded', remaining, status: 429 };
    }
    return this.router.handle(method, path, options);
  }
}

// --- Background Tasks ---

async function backgroundCleanup(db, intervalMs = 300000) {
  while (true) {
    await new Promise((resolve) => setTimeout(resolve, intervalMs));
    const inactive = db.listUsers().filter((u) => !u.isActive);
    for (const user of inactive) {
      db.deleteUser(user.id);
      console.log(`Cleaned up inactive user: ${user.username}`);
    }
  }
}

// --- Factory ---

function createApp() {
  const app = new Application();
  console.log(`Application initialized with ${app.db.listUsers().length} users`);
  return app;
}

module.exports = {
  User,
  Post,
  Database,
  AuthManager,
  RateLimiter,
  APIRouter,
  UserService,
  PostService,
  Application,
  createApp,
  UserRole,
  Permissions,
};
