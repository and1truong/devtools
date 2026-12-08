// The tokenizer of sucrase, which analyze.ts uses to find the require calls of
// compiled code. The package ships no types at these paths. The version is
// pinned in bun.lock, and analyze.test.ts fails if this changes under it.

declare module "sucrase/dist/esm/parser/index.js" {
  export function parse(
    input: string,
    isJSXEnabled: boolean,
    isTypeScriptEnabled: boolean,
    isFlowEnabled: boolean,
  ): { tokens: { type: number; start: number; end: number }[] };
}

declare module "sucrase/dist/esm/parser/tokenizer/types.js" {
  export const TokenType: {
    readonly name: number;
    readonly string: number;
    readonly template: number;
    readonly backQuote: number;
    readonly parenL: number;
    readonly parenR: number;
    readonly dot: number;
    readonly questionDot: number;
  };
}
