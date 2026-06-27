import os
from typing import List

class UserService:
    def __init__(self, db_url: str):
        self.db_url = db_url

    def get_user(self, user_id: int) -> dict:
        return {"id": user_id, "name": "test"}

def create_user(name: str) -> dict:
    return {"name": name}

DEFAULT_TIMEOUT = 30
