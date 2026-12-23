// #define 后面的内容。不一定是完整的语句，所以只切词，写什么都不会错。C 和 C++ 都用
module.exports = grammar({
  name: 'cmacro',
  extras: () => [/\s/],
  rules: {
    source: ($) => repeat(choice($.comment, $.string, $.number, $.call, $.member, $.scope, $.word, $.operator, $.continuation, $.punctuation, '(')),
    comment: () => token(choice(/\/\/[^\n]*/, /\/\*([^*]|\*+[^*/])*(\*+\/)?/)),
    string: () => token(seq(/(u8|[uUL])?/, choice(/"([^"\\\n]|\\[\s\S])*"?/, /'([^'\\\n]|\\[\s\S])*'?/))),
    number: () => token(/\.?\d([\w.']|[eEpP][+-])*/),
    // 函数名和左括号，右括号不配对
    call: ($) => prec(1, seq(field('name', choice($.word, $.member)), '(')),
    member: ($) => seq(choice('.', '->'), field('name', $.word)),
    // C++ 的 std::
    scope: ($) => prec(1, seq(field('name', $.word), '::')),
    word: () => token(/[\p{L}_][\p{L}\p{N}_]*/),
    operator: () => token(choice('+', '-', '*', '/', '%', '=', '==', '!=', '<', '>', '<=', '>=', '<<', '>>', '&', '&&', '|', '||', '^', '~', '!', '?', ':', '++', '--', '+=', '-=', '*=', '/=', '|=', '&=', '^=', '%=', '<<=', '>>=')),
    continuation: () => token(prec(1, /\\\r?\n/)),
    punctuation: () => token(prec(-1, /[^\s(]/)),
  },
})
