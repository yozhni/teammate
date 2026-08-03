/**
 * Express-style web application with user management, authentication, and API endpoints.
 * TypeScript implementation with interfaces, generics, and type guards.
 */

import crypto from 'crypto';

// --- Enums and Constants ---

export enum UserRole {
  ADMIN = 'admin',
  EDITOR = 'editor',
  VIEWER = 'viewer',
}

export const Permissions: Record<UserRole, string[]> = {
  [UserRole.ADMIN]: ['read', 'write', 'delete', 'admin'],
  [UserRole.EDITOR]: ['read', 'write'],
  [UserRole.VIEWER]: ['read'],
};

const RATE_LIMIT_WINDOW = 60 * 1000;
const RATE_LIMIT_MAX = 100;

// --- Interfaces ---

export interface UserData {
  id: number;
  username: string;
  email: string;
  role: UserRole;
  createdAt: string;
  lastLogin: string | null;
  isActive: boolean;
}

export interface PostData {
  id: number;
  title: string;
  content: string;
  authorId: number;
  tags: string[];
  createdAt: string;
  updatedAt: string | null;
  isPublished: boolean;
}

export interface PostDetails extends PostData {
  author: UserData | null;
  wordCount: number;
  readingTimeMinutes: number;
}

export interface ApiResponse<T = unknown> {
  data?: T;
  error?: string;
  status: number;
}

export interface RouteHandler {
  (req: Request): Promise<ApiResponse> | ApiResponse;
}

export interface Request {
  token?: string;
  user?: User;
  userId?: number;
  data?: Record<string, unknown>;
  query?: string;
}

// --- Data Classes ---

export class User {
  id: number;
  username: string;
  email: string;
  role: UserRole;
  createdAt: Date;
  lastLogin: Date | null;
  isActive: boolean;

  constructor(id: number, username: string, email: string, role: UserRole) {
    this.id = id;
    this.username = username;
    this.email = email;
    this.role = role;
    this.createdAt = new Date();
    this.lastLogin = null;
    this.isActive = true;
  }

  toDict(): UserData {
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

  hasPermission(permission: string): boolean {
    const perms = Permissions[this.role] ?? [];
    return perms.includes(permission);
  }
}

export class Post {
  id: number;
  title: string;
  content: string;
  authorId: number;
  tags: string[];
  createdAt: Date;
  updatedAt: Date | null;
  isPublished: boolean;

  constructor(
    id: number,
    title: string,
    content: string,
    authorId: number,
    tags: string[] = []
  ) {
    this.id = id;
    this.title = title;
    this.content = content;
    this.authorId = authorId;
    this.tags = tags;
    this.createdAt = new Date();
    this.updatedAt = null;
    this.isPublished = false;
  }

  toDict(): PostData {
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

export class Database {
  private _users: Map<number, User> = new Map();
  private _posts: Map<number, Post> = new Map();
  private _nextUserId: number = 1;
  private _nextPostId: number = 1;

  createUser(username: string, email: string, role: UserRole): User {
    const user = new User(this._nextUserId++, username, email, role);
    this._users.set(user.id, user);
    console.log(`Created user: ${username} (id=${user.id})`);
    return user;
  }

  getUser(userId: number): User | null {
    return this._users.get(userId) ?? null;
  }

  getUserByUsername(username: string): User | null {
    for (const user of this._users.values()) {
      if (user.username === username) return user;
    }
    return null;
  }

  updateUser(userId: number, updates: Partial<User>): User | null {
    const user = this._users.get(userId);
    if (!user) return null;
    Object.assign(user, updates);
    return user;
  }

  deleteUser(userId: number): boolean {
    if (this._users.has(userId)) {
      this._users.delete(userId);
      console.log(`Deleted user id=${userId}`);
      return true;
    }
    return false;
  }

  listUsers(activeOnly: boolean = false): User[] {
    let users = Array.from(this._users.values());
    if (activeOnly) users = users.filter((u) => u.isActive);
    return users.sort((a, b) => a.id - b.id);
  }

  createPost(
    title: string,
    content: string,
    authorId: number,
    tags: string[] = []
  ): Post {
    const post = new Post(this._nextPostId++, title, content, authorId, tags);
    this._posts.set(post.id, post);
    console.log(`Created post: ${title} (id=${post.id})`);
    return post;
  }

  getPost(postId: number): Post | null {
    return this._posts.get(postId) ?? null;
  }

  listPosts(authorId: number | null = null, publishedOnly: boolean = false): Post[] {
    let posts = Array.from(this._posts.values());
    if (authorId !== null) posts = posts.filter((p) => p.authorId === authorId);
    if (publishedOnly) posts = posts.filter((p) => p.isPublished);
    return posts.sort((a, b) => b.createdAt.getTime() - a.createdAt.getTime());
  }

  searchPosts(query: string): Post[] {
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

export class AuthManager {
  private _db: Database;
  private _secretKey: string;
  private _sessions: Map<string, number> = new Map();
  private _resetTokens: Map<string, { userId: number; expiresAt: number }> = new Map();

  constructor(db: Database, secretKey: string = 'dev-secret') {
    this._db = db;
    this._secretKey = secretKey;
  }

  private _hashPassword(password: string): string {
    return crypto
      .createHash('sha256')
      .update(`${this._secretKey}:${password}`)
      .digest('hex');
  }

  login(username: string, password: string): string | null {
    const user = this._db.getUserByUsername(username);
    if (!user || !user.isActive) {
      console.warn(`Login failed for user: ${username}`);
      return null;
    }
    const token = this._hashPassword(`${username}:${Date.now()}`);
    this._sessions.set(token, user.id);
    this._db.updateUser(user.id, { lastLogin: new Date() } as Partial<User>);
    console.log(`User ${username} logged in`);
    return token;
  }

  logout(token: string): boolean {
    return this._sessions.delete(token);
  }

  getCurrentUser(token: string): User | null {
    const userId = this._sessions.get(token);
    if (!userId) return null;
    return this._db.getUser(userId);
  }

  generateResetToken(userId: number): string | null {
    const user = this._db.getUser(userId);
    if (!user) return null;
    const token = this._hashPassword(`reset:${userId}:${Date.now()}`);
    this._resetTokens.set(token, {
      userId,
      expiresAt: Date.now() + 3600 * 1000,
    });
    return token;
  }

  useResetToken(token: string, newPassword: string): boolean {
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

export class RateLimiter {
  private _maxRequests: number;
  private _windowMs: number;
  private _requests: Map<number, number[]> = new Map();

  constructor(maxRequests: number = RATE_LIMIT_MAX, windowMs: number = RATE_LIMIT_WINDOW) {
    this._maxRequests = maxRequests;
    this._windowMs = windowMs;
  }

  check(userId: number): boolean {
    const now = Date.now();
    const cutoff = now - this._windowMs;
    if (!this._requests.has(userId)) this._requests.set(userId, []);
    const reqs = this._requests.get(userId)!;
    this._requests.set(
      userId,
      reqs.filter((t) => t > cutoff)
    );
    if (this._requests.get(userId)!.length >= this._maxRequests) return false;
    this._requests.get(userId)!.push(now);
    return true;
  }

  getRemaining(userId: number): number {
    const now = Date.now();
    const cutoff = now - this._windowMs;
    const reqs = this._requests.get(userId) ?? [];
    const recent = reqs.filter((t) => t > cutoff);
    return Math.max(0, this._maxRequests - recent.length);
  }
}

// --- API Router ---

export class APIRouter {
  private _routes: Map<string, RouteHandler> = new Map();

  register(method: string, path: string, handler: RouteHandler): void {
    this._routes.set(`${method.toUpperCase()} ${path}`, handler);
  }

  get(path: string, handler: RouteHandler): void {
    this.register('GET', path, handler);
  }

  post(path: string, handler: RouteHandler): void {
    this.register('POST', path, handler);
  }

  put(path: string, handler: RouteHandler): void {
    this.register('PUT', path, handler);
  }

  delete(path: string, handler: RouteHandler): void {
    this.register('DELETE', path, handler);
  }

  handle(method: string, path: string, req: Request): ApiResponse {
    const key = `${method.toUpperCase()} ${path}`;
    const handler = this._routes.get(key);
    if (!handler) return { error: 'not found', status: 404 };
    return handler(req);
  }
}

// --- Decorators / Middleware ---

export function requireAuth(handler: RouteHandler): RouteHandler {
  return async function (req: Request): Promise<ApiResponse> {
    if (!req.token) return { error: 'authentication required', status: 401 };
    return handler(req);
  };
}

export function requirePermission(permission: string) {
  return function (handler: RouteHandler): RouteHandler {
    return async function (req: Request): Promise<ApiResponse> {
      const user = req.user;
      if (!user || !user.hasPermission(permission)) {
        return { error: `permission '${permission}' required`, status: 403 };
      }
      return handler(req);
    };
  };
}

// --- Services ---

export class UserService {
  private _db: Database;
  private _auth: AuthManager;

  constructor(db: Database, auth: AuthManager) {
    this._db = db;
    this._auth = auth;
  }

  register(
    username: string,
    email: string,
    password: string
  ): { user: User; token: string | null } {
    const existing = this._db.getUserByUsername(username);
    if (existing) throw new Error(`Username '${username}' already taken`);
    if (!this._validateEmail(email)) throw new Error(`Invalid email: ${email}`);
    const user = this._db.createUser(username, email, UserRole.VIEWER);
    const token = this._auth.login(username, password);
    return { user, token };
  }

  getProfile(userId: number): (UserData & { postCount: number }) | null {
    const user = this._db.getUser(userId);
    if (!user) return null;
    const profile = user.toDict();
    const posts = this._db.listPosts(userId);
    return { ...profile, postCount: posts.length };
  }

  updateProfile(
    userId: number,
    updates: { username?: string; email?: string }
  ): User {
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
    return this._db.updateUser(userId, updates as Partial<User>)!;
  }

  deactivateUser(userId: number): boolean {
    const user = this._db.getUser(userId);
    if (!user) return false;
    this._db.updateUser(userId, { isActive: false } as Partial<User>);
    console.log(`Deactivated user: ${user.username}`);
    return true;
  }

  private _validateEmail(email: string): boolean {
    return /^[a-zA-Z0-9._%+-]+@[a-zA-Z0-9.-]+\.[a-zA-Z]{2,}$/.test(email);
  }
}

export class PostService {
  private _db: Database;

  constructor(db: Database) {
    this._db = db;
  }

  create(
    title: string,
    content: string,
    authorId: number,
    tags: string[] = []
  ): Post {
    if (!title.trim()) throw new Error('Title cannot be empty');
    if (!content.trim()) throw new Error('Content cannot be empty');
    const sanitized = tags.map((t) => this._sanitizeTag(t));
    return this._db.createPost(title.trim(), content.trim(), authorId, sanitized);
  }

  publish(postId: number, authorId: number): Post | null {
    const post = this._db.getPost(postId);
    if (!post) return null;
    if (post.authorId !== authorId) throw new Error('Only the author can publish');
    this._db.updatePost(postId, {
      isPublished: true,
      updatedAt: new Date(),
    } as Partial<Post>);
    return this._db.getPost(postId);
  }

  getFeed(limit: number = 20, offset: number = 0): Post[] {
    const posts = this._db.listPosts(null, true);
    return posts.slice(offset, offset + limit);
  }

  getUserFeed(userId: number, limit: number = 20): Post[] {
    return this._db.listPosts(userId).slice(0, limit);
  }

  search(query: string): Post[] {
    return this._db.searchPosts(query);
  }

  getPostDetails(postId: number): PostDetails | null {
    const post = this._db.getPost(postId);
    if (!post) return null;
    const author = this._db.getUser(post.authorId);
    const result = post.toDict();
    return {
      ...result,
      author: author ? author.toDict() : null,
      wordCount: post.content.split(/\s+/).length,
      readingTimeMinutes: Math.max(
        1,
        Math.floor(post.content.split(/\s+/).length / 200)
      ),
    };
  }

  private _sanitizeTag(tag: string): string {
    return tag.toLowerCase().trim().replace(/[^a-z0-9-]/g, '');
  }
}

// --- Application ---

export class Application {
  db: Database;
  auth: AuthManager;
  userService: UserService;
  postService: PostService;
  rateLimiter: RateLimiter;
  router: APIRouter;

  constructor() {
    this.db = new Database();
    this.auth = new AuthManager(this.db);
    this.userService = new UserService(this.db, this.auth);
    this.postService = new PostService(this.db);
    this.rateLimiter = new RateLimiter();
    this.router = new APIRouter();
    this._setupRoutes();
  }

  private _setupRoutes(): void {
    this.router.get('/users', this._listUsers.bind(this));
    this.router.get('/users/:id', this._getUser.bind(this));
    this.router.post('/users', this._createUser.bind(this));
    this.router.get('/posts', this._listPosts.bind(this));
    this.router.get('/posts/:id', this._getPost.bind(this));
    this.router.post('/posts', this._createPost.bind(this));
    this.router.post('/posts/:id/publish', this._publishPost.bind(this));
    this.router.get('/search', this._search.bind(this));
  }

  private async _listUsers(req: Request): Promise<ApiResponse> {
    const users = this.db.listUsers(true);
    return { data: { users: users.map((u) => u.toDict()) }, status: 200 };
  }

  private async _getUser(req: Request): Promise<ApiResponse> {
    const userId = parseInt((req.data?.id as string) ?? '0', 10);
    const profile = this.userService.getProfile(userId);
    if (!profile) return { error: 'user not found', status: 404 };
    return { data: profile, status: 200 };
  }

  private async _createUser(req: Request): Promise<ApiResponse> {
    const data = req.data ?? {};
    try {
      const { user, token } = this.userService.register(
        data.username as string,
        data.email as string,
        data.password as string
      );
      return { data: { user: user.toDict(), token }, status: 201 };
    } catch (e) {
      return { error: (e as Error).message, status: 400 };
    }
  }

  private async _listPosts(req: Request): Promise<ApiResponse> {
    const posts = this.postService.getFeed();
    return { data: { posts: posts.map((p) => p.toDict()) }, status: 200 };
  }

  private async _getPost(req: Request): Promise<ApiResponse> {
    const postId = parseInt((req.data?.id as string) ?? '0', 10);
    const details = this.postService.getPostDetails(postId);
    if (!details) return { error: 'post not found', status: 404 };
    return { data: details, status: 200 };
  }

  private async _createPost(req: Request): Promise<ApiResponse> {
    if (!req.user) return { error: 'authentication required', status: 401 };
    try {
      const post = this.postService.create(
        req.data?.title as string,
        req.data?.content as string,
        req.user.id,
        (req.data?.tags as string[]) ?? []
      );
      return { data: post.toDict(), status: 201 };
    } catch (e) {
      return { error: (e as Error).message, status: 400 };
    }
  }

  private async _publishPost(req: Request): Promise<ApiResponse> {
    if (!req.user) return { error: 'authentication required', status: 401 };
    const postId = parseInt((req.data?.id as string) ?? '0', 10);
    const post = this.postService.publish(postId, req.user.id);
    if (!post) return { error: 'post not found', status: 404 };
    return { data: post.toDict(), status: 200 };
  }

  private async _search(req: Request): Promise<ApiResponse> {
    const query = req.query ?? '';
    const posts = this.postService.search(query);
    return { data: { posts: posts.map((p) => p.toDict()), count: posts.length }, status: 200 };
  }

  handleRequest(method: string, path: string, options: Partial<Request> = {}): ApiResponse {
    const { userId } = options;
    if (userId && !this.rateLimiter.check(userId)) {
      const remaining = this.rateLimiter.getRemaining(userId);
      return { error: 'rate limit exceeded', status: 429 };
    }
    return this.router.handle(method, path, options as Request);
  }
}

// --- Background Tasks ---

async function backgroundCleanup(db: Database, intervalMs: number = 300000): Promise<void> {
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

export function createApp(): Application {
  const app = new Application();
  console.log(`Application initialized with ${app.db.listUsers().length} users`);
  return app;
}
