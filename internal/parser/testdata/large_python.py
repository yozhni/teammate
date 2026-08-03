"""Flask-style web application with user management, authentication, and API endpoints."""

import os
import sys
import json
import hashlib
import logging
from typing import Optional, List, Dict, Any, Tuple
from datetime import datetime, timedelta
from functools import wraps
from dataclasses import dataclass, field
from enum import Enum
import asyncio
import re

logger = logging.getLogger(__name__)


class UserRole(Enum):
    ADMIN = "admin"
    EDITOR = "editor"
    VIEWER = "viewer"


@dataclass
class User:
    id: int
    username: str
    email: str
    role: UserRole
    created_at: datetime = field(default_factory=datetime.now)
    last_login: Optional[datetime] = None
    is_active: bool = True

    def to_dict(self) -> Dict[str, Any]:
        return {
            "id": self.id,
            "username": self.username,
            "email": self.email,
            "role": self.role.value,
            "created_at": self.created_at.isoformat(),
            "last_login": self.last_login.isoformat() if self.last_login else None,
            "is_active": self.is_active,
        }

    def has_permission(self, permission: str) -> bool:
        permissions = {
            UserRole.ADMIN: ["read", "write", "delete", "admin"],
            UserRole.EDITOR: ["read", "write"],
            UserRole.VIEWER: ["read"],
        }
        return permission in permissions.get(self.role, [])


@dataclass
class Post:
    id: int
    title: str
    content: str
    author_id: int
    tags: List[str] = field(default_factory=list)
    created_at: datetime = field(default_factory=datetime.now)
    updated_at: Optional[datetime] = None
    is_published: bool = False

    def to_dict(self) -> Dict[str, Any]:
        return {
            "id": self.id,
            "title": self.title,
            "content": self.content,
            "author_id": self.author_id,
            "tags": self.tags,
            "created_at": self.created_at.isoformat(),
            "updated_at": self.updated_at.isoformat() if self.updated_at else None,
            "is_published": self.is_published,
        }


class Database:
    """In-memory database for demonstration purposes."""

    def __init__(self) -> None:
        self._users: Dict[int, User] = {}
        self._posts: Dict[int, Post] = {}
        self._next_user_id: int = 1
        self._next_post_id: int = 1

    def create_user(self, username: str, email: str, role: UserRole) -> User:
        user = User(
            id=self._next_user_id,
            username=username,
            email=email,
            role=role,
        )
        self._users[user.id] = user
        self._next_user_id += 1
        logger.info("Created user: %s (id=%d)", username, user.id)
        return user

    def get_user(self, user_id: int) -> Optional[User]:
        return self._users.get(user_id)

    def get_user_by_username(self, username: str) -> Optional[User]:
        for user in self._users.values():
            if user.username == username:
                return user
        return None

    def update_user(self, user_id: int, **kwargs: Any) -> Optional[User]:
        user = self._users.get(user_id)
        if user is None:
            return None
        for key, value in kwargs.items():
            if hasattr(user, key):
                setattr(user, key, value)
        return user

    def delete_user(self, user_id: int) -> bool:
        if user_id in self._users:
            del self._users[user_id]
            logger.info("Deleted user id=%d", user_id)
            return True
        return False

    def list_users(self, active_only: bool = False) -> List[User]:
        users = list(self._users.values())
        if active_only:
            users = [u for u in users if u.is_active]
        return sorted(users, key=lambda u: u.id)

    def create_post(self, title: str, content: str, author_id: int, tags: Optional[List[str]] = None) -> Post:
        post = Post(
            id=self._next_post_id,
            title=title,
            content=content,
            author_id=author_id,
            tags=tags or [],
        )
        self._posts[post.id] = post
        self._next_post_id += 1
        logger.info("Created post: %s (id=%d)", title, post.id)
        return post

    def get_post(self, post_id: int) -> Optional[Post]:
        return self._posts.get(post_id)

    def list_posts(self, author_id: Optional[int] = None, published_only: bool = False) -> List[Post]:
        posts = list(self._posts.values())
        if author_id is not None:
            posts = [p for p in posts if p.author_id == author_id]
        if published_only:
            posts = [p for p in posts if p.is_published]
        return sorted(posts, key=lambda p: p.created_at, reverse=True)

    def search_posts(self, query: str) -> List[Post]:
        query_lower = query.lower()
        results = []
        for post in self._posts.values():
            if query_lower in post.title.lower() or query_lower in post.content.lower():
                results.append(post)
            elif any(query_lower in tag.lower() for tag in post.tags):
                results.append(post)
        return results


class AuthManager:
    """Handles authentication and session management."""

    def __init__(self, db: Database, secret_key: str = "dev-secret") -> None:
        self._db = db
        self._secret_key = secret_key
        self._sessions: Dict[str, int] = {}
        self._reset_tokens: Dict[str, Tuple[int, datetime]] = {}

    def _hash_password(self, password: str) -> str:
        salted = f"{self._secret_key}:{password}"
        return hashlib.sha256(salted.encode()).hexdigest()

    def login(self, username: str, password: str) -> Optional[str]:
        user = self._db.get_user_by_username(username)
        if user is None or not user.is_active:
            logger.warning("Login failed for user: %s", username)
            return None
        token = self._hash_password(f"{username}:{datetime.now().isoformat()}")
        self._sessions[token] = user.id
        self._db.update_user(user.id, last_login=datetime.now())
        logger.info("User %s logged in", username)
        return token

    def logout(self, token: str) -> bool:
        if token in self._sessions:
            del self._sessions[token]
            return True
        return False

    def get_current_user(self, token: str) -> Optional[User]:
        user_id = self._sessions.get(token)
        if user_id is None:
            return None
        return self._db.get_user(user_id)

    def generate_reset_token(self, user_id: int) -> Optional[str]:
        user = self._db.get_user(user_id)
        if user is None:
            return None
        token = self._hash_password(f"reset:{user_id}:{datetime.now().isoformat()}")
        self._reset_tokens[token] = (user_id, datetime.now() + timedelta(hours=1))
        return token

    def use_reset_token(self, token: str, new_password: str) -> bool:
        if token not in self._reset_tokens:
            return False
        user_id, expires_at = self._reset_tokens.pop(token)
        if datetime.now() > expires_at:
            logger.warning("Reset token expired for user id=%d", user_id)
            return False
        logger.info("Password reset for user id=%d", user_id)
        return True


def require_auth(func: Any) -> Any:
    """Decorator to require authentication for endpoint handlers."""
    @wraps(func)
    def wrapper(*args: Any, **kwargs: Any) -> Any:
        token = kwargs.get("token") or (args[0] if args else None)
        if token is None:
            return {"error": "authentication required"}, 401
        return func(*args, **kwargs)
    return wrapper


def require_permission(permission: str) -> Any:
    """Decorator to require a specific permission."""
    def decorator(func: Any) -> Any:
        @wraps(func)
        def wrapper(*args: Any, **kwargs: Any) -> Any:
            user = kwargs.get("user")
            if user is None or not user.has_permission(permission):
                return {"error": f"permission '{permission}' required"}, 403
            return func(*args, **kwargs)
        return wrapper
    return decorator


class APIRouter:
    """Simple API router for handling HTTP requests."""

    def __init__(self) -> None:
        self._routes: Dict[str, Any] = {}

    def register(self, method: str, path: str, handler: Any) -> None:
        key = f"{method.upper()} {path}"
        self._routes[key] = handler
        logger.debug("Registered route: %s", key)

    def get(self, path: str, handler: Any) -> None:
        self.register("GET", path, handler)

    def post(self, path: str, handler: Any) -> None:
        self.register("POST", path, handler)

    def put(self, path: str, handler: Any) -> None:
        self.register("PUT", path, handler)

    def delete(self, path: str, handler: Any) -> None:
        self.register("DELETE", path, handler)

    def handle(self, method: str, path: str, **kwargs: Any) -> Any:
        key = f"{method.upper()} {path}"
        handler = self._routes.get(key)
        if handler is None:
            return {"error": "not found"}, 404
        return handler(**kwargs)


class UserService:
    """Business logic for user operations."""

    def __init__(self, db: Database, auth: AuthManager) -> None:
        self._db = db
        self._auth = auth

    def register_user(self, username: str, email: str, password: str) -> Tuple[User, str]:
        existing = self._db.get_user_by_username(username)
        if existing is not None:
            raise ValueError(f"Username '{username}' already taken")
        if not self._validate_email(email):
            raise ValueError(f"Invalid email: {email}")
        user = self._db.create_user(username, email, UserRole.VIEWER)
        token = self._auth.login(username, password)
        return user, token

    def get_profile(self, user_id: int) -> Optional[Dict[str, Any]]:
        user = self._db.get_user(user_id)
        if user is None:
            return None
        profile = user.to_dict()
        posts = self._db.list_posts(author_id=user_id)
        profile["post_count"] = len(posts)
        return profile

    def update_profile(self, user_id: int, username: Optional[str] = None, email: Optional[str] = None) -> User:
        user = self._db.get_user(user_id)
        if user is None:
            raise ValueError(f"User not found: {user_id}")
        updates: Dict[str, Any] = {}
        if username is not None:
            existing = self._db.get_user_by_username(username)
            if existing is not None and existing.id != user_id:
                raise ValueError(f"Username '{username}' already taken")
            updates["username"] = username
        if email is not None:
            if not self._validate_email(email):
                raise ValueError(f"Invalid email: {email}")
            updates["email"] = email
        updated = self._db.update_user(user_id, **updates)
        return updated  # type: ignore

    def deactivate_user(self, user_id: int) -> bool:
        user = self._db.get_user(user_id)
        if user is None:
            return False
        self._db.update_user(user_id, is_active=False)
        logger.info("Deactivated user: %s", user.username)
        return True

    @staticmethod
    def _validate_email(email: str) -> bool:
        pattern = r"^[a-zA-Z0-9._%+-]+@[a-zA-Z0-9.-]+\.[a-zA-Z]{2,}$"
        return bool(re.match(pattern, email))


class PostService:
    """Business logic for post operations."""

    def __init__(self, db: Database) -> None:
        self._db = db

    def create_post(self, title: str, content: str, author_id: int, tags: Optional[List[str]] = None) -> Post:
        if not title.strip():
            raise ValueError("Title cannot be empty")
        if not content.strip():
            raise ValueError("Content cannot be empty")
        sanitized_tags = [self._sanitize_tag(tag) for tag in (tags or [])]
        return self._db.create_post(title.strip(), content.strip(), author_id, sanitized_tags)

    def publish_post(self, post_id: int, author_id: int) -> Optional[Post]:
        post = self._db.get_post(post_id)
        if post is None:
            return None
        if post.author_id != author_id:
            raise PermissionError("Only the author can publish")
        self._db.update_post(post_id, is_published=True, updated_at=datetime.now())
        return self._db.get_post(post_id)

    def get_feed(self, limit: int = 20, offset: int = 0) -> List[Post]:
        posts = self._db.list_posts(published_only=True)
        return posts[offset: offset + limit]

    def get_user_feed(self, user_id: int, limit: int = 20) -> List[Post]:
        posts = self._db.list_posts(author_id=user_id)
        return posts[:limit]

    def search(self, query: str) -> List[Post]:
        return self._db.search_posts(query)

    def get_post_with_details(self, post_id: int) -> Optional[Dict[str, Any]]:
        post = self._db.get_post(post_id)
        if post is None:
            return None
        author = self._db.get_user(post.author_id)
        result = post.to_dict()
        result["author"] = author.to_dict() if author else None
        result["word_count"] = len(post.content.split())
        result["reading_time_minutes"] = max(1, result["word_count"] // 200)
        return result

    @staticmethod
    def _sanitize_tag(tag: str) -> str:
        return re.sub(r"[^a-zA-Z0-9-]", "", tag.lower().strip())


class RateLimiter:
    """Simple token bucket rate limiter."""

    def __init__(self, max_requests: int = 100, window_seconds: int = 60) -> None:
        self._max_requests = max_requests
        self._window_seconds = window_seconds
        self._requests: Dict[int, List[datetime]] = {}

    def check(self, user_id: int) -> bool:
        now = datetime.now()
        cutoff = now - timedelta(seconds=self._window_seconds)
        if user_id not in self._requests:
            self._requests[user_id] = []
        self._requests[user_id] = [
            t for t in self._requests[user_id] if t > cutoff
        ]
        if len(self._requests[user_id]) >= self._max_requests:
            return False
        self._requests[user_id].append(now)
        return True

    def get_remaining(self, user_id: int) -> int:
        now = datetime.now()
        cutoff = now - timedelta(seconds=self._window_seconds)
        requests = self._requests.get(user_id, [])
        recent = [t for t in requests if t > cutoff]
        return max(0, self._max_requests - len(recent))


class Application:
    """Main application container."""

    def __init__(self) -> None:
        self.db = Database()
        self.auth = AuthManager(self.db)
        self.user_service = UserService(self.db, self.auth)
        self.post_service = PostService(self.db)
        self.rate_limiter = RateLimiter()
        self.router = APIRouter()
        self._setup_routes()

    def _setup_routes(self) -> None:
        self.router.get("/users", self._list_users)
        self.router.get("/users/{id}", self._get_user)
        self.router.post("/users", self._create_user)
        self.router.get("/posts", self._list_posts)
        self.router.get("/posts/{id}", self._get_post)
        self.router.post("/posts", self._create_post)
        self.router.post("/posts/{id}/publish", self._publish_post)
        self.router.get("/search", self._search)

    def _list_users(self, **kwargs: Any) -> Dict[str, Any]:
        users = self.db.list_users(active_only=True)
        return {"users": [u.to_dict() for u in users]}

    def _get_user(self, user_id: int = 0, **kwargs: Any) -> Any:
        profile = self.user_service.get_profile(user_id)
        if profile is None:
            return {"error": "user not found"}, 404
        return profile

    def _create_user(self, **kwargs: Any) -> Any:
        data = kwargs.get("data", {})
        username = data.get("username", "")
        email = data.get("email", "")
        password = data.get("password", "")
        try:
            user, token = self.user_service.register_user(username, email, password)
            return {"user": user.to_dict(), "token": token}
        except ValueError as e:
            return {"error": str(e)}, 400

    def _list_posts(self, **kwargs: Any) -> Dict[str, Any]:
        posts = self.post_service.get_feed()
        return {"posts": [p.to_dict() for p in posts]}

    def _get_post(self, post_id: int = 0, **kwargs: Any) -> Any:
        details = self.post_service.get_post_with_details(post_id)
        if details is None:
            return {"error": "post not found"}, 404
        return details

    def _create_post(self, **kwargs: Any) -> Any:
        data = kwargs.get("data", {})
        user = kwargs.get("user")
        if user is None:
            return {"error": "authentication required"}, 401
        try:
            post = self.post_service.create_post(
                title=data.get("title", ""),
                content=data.get("content", ""),
                author_id=user.id,
                tags=data.get("tags"),
            )
            return post.to_dict()
        except (ValueError, PermissionError) as e:
            return {"error": str(e)}, 400

    def _publish_post(self, post_id: int = 0, **kwargs: Any) -> Any:
        user = kwargs.get("user")
        if user is None:
            return {"error": "authentication required"}, 401
        post = self.post_service.publish_post(post_id, user.id)
        if post is None:
            return {"error": "post not found"}, 404
        return post.to_dict()

    def _search(self, query: str = "", **kwargs: Any) -> Dict[str, Any]:
        posts = self.post_service.search(query)
        return {"posts": [p.to_dict() for p in posts], "count": len(posts)}

    def handle_request(self, method: str, path: str, **kwargs: Any) -> Any:
        if not self.rate_limiter.check(kwargs.get("user_id", 0)):
            remaining = self.rate_limiter.get_remaining(kwargs.get("user_id", 0))
            return {"error": "rate limit exceeded", "remaining": remaining}, 429
        return self.router.handle(method, path, **kwargs)


async def background_cleanup(db: Database, interval_seconds: int = 300) -> None:
    """Periodically clean up inactive users and old posts."""
    while True:
        await asyncio.sleep(interval_seconds)
        inactive = [u for u in db.list_users() if not u.is_active]
        for user in inactive:
            db.delete_user(user.id)
            logger.info("Cleaned up inactive user: %s", user.username)


def create_app() -> Application:
    """Application factory function."""
    app = Application()
    logger.info("Application initialized")
    return app


if __name__ == "__main__":
    logging.basicConfig(level=logging.INFO)
    app = create_app()
    print(f"Starting application with {len(app.db.list_users())} users")
