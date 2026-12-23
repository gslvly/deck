// SQL 的小语法：只切词，不管句子对不对，各家方言都能用。哪些词是关键字写在 deck.scm 里
module.exports = grammar({
  name: 'sql',
  extras: () => [/\s/, '\ufeff'],
  rules: {
    source: ($) => repeat(choice($.statement, ';')),
    statement: ($) => prec.right(repeat1($._token)),
    _token: ($) => choice($.comment, $.string, $.quoted_name, $.bracketed_name, $.number, $.parameter, $.qualified_name, $.call, $.word, $.punctuation, '(', ')'),
    // 函数名和左括号，右括号不配对：写到一半也不会错
    call: ($) => prec(1, seq(field('name', $.word), '(')),
    // 没关上的注释和引号一直染到底，看得出是哪里漏了
    comment: () => token(choice(/--[^\n]*/, /\/\*([^*]|\*+[^*/])*(\*+\/)?/)),
    string: () => token(/[nN]?'([^'\\]|\\[\s\S]|'')*'?/),
    quoted_name: () => token(choice(/`[^`]*`?/, /"([^"\\]|\\[\s\S]|"")*"?/)),
    bracketed_name: () => token(/\[[^\]\n]*\]/),
    number: () => token(/\d+(\.\d+)?([eE][+-]?\d+)?/),
    parameter: () => token(/(@@?|#)[\p{L}\p{N}_]+/),
    // a.b 里的词都不是关键字
    qualified_name: () => token(/[\p{L}_][\p{L}\p{N}_$]*(\.[\p{L}_][\p{L}\p{N}_$]*)+/),
    word: () => token(/[\p{L}_][\p{L}\p{N}_$]*/),
    punctuation: () => token(prec(-1, /[^\s;()]/)),
  },
})
