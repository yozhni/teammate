export function greet(name: string): string {
  return `Hello, ${name}`;
}

export class Greeter {
  greet(): string {
    return greet("world");
  }
}
