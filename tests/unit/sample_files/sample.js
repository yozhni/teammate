import express from 'express';

class UserService {
    constructor(dbUrl) {
        this.dbUrl = dbUrl;
    }

    getUser(userId) {
        return { id: userId, name: 'test' };
    }
}

function createUser(name) {
    return { name };
}

const DEFAULT_TIMEOUT = 30;
