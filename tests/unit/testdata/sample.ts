import { Request, Response } from 'express';

interface User {
    id: number;
    name: string;
}

class UserService {
    getUser(userId: number): User {
        return { id: userId, name: 'test' };
    }
}

function createUser(name: string): User {
    return { id: 0, name };
}

const DEFAULT_TIMEOUT: number = 30;
