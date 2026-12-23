// .env 的语法，自己写的。现成的那份碰到 JSON 取值、${A:-b}、没配对的引号会报错，还会带歪后面的行
module.exports = grammar({
  name: 'dotenv',
  extras: () => [/[ \t\r\f\ufeff]/],
  rules: {
    document: ($) => seq(optional($._line), repeat(seq('\n', optional($._line)))),
    _line: ($) => choice($.comment, $.assignment),
    comment: () => token(prec(1, /#[^\n]*/)),
    assignment: ($) => prec.right(seq(optional('export'), $.name, repeat($._junk), optional(seq('=', optional($.value), optional($.comment))))),
    name: () => /[^\s=#]+/,
    _junk: ($) => $.name,
    value: ($) => prec.right(repeat1(choice($.string, $.text, '$', $.variable))),
    // 井号前面有空格才是注释
    text: () => /[^\s"'$#][^\s"'$]*|\\/,
    // 没关上的引号到行尾为止
    string: ($) => choice(
      prec.right(seq('"', repeat(choice($.variable, $.escape, token.immediate(prec(1, /[^"\\$\n]+|\$|\\/)))), optional(token.immediate(prec(2, '"'))))),
      prec.right(seq("'", optional(token.immediate(prec(1, /[^'\n]+/))), optional(token.immediate(prec(2, "'"))))),
    ),
    escape: () => token.immediate(prec(2, /\\["'\\bfnrt]/)),
    variable: ($) => choice(seq(token(prec(2, '${')), optional($.name_used), optional($.fallback), '}'), alias(token(prec(3, /\$[A-Za-z_][0-9A-Za-z_]*/)), $.name_used)),
    name_used: () => token.immediate(/[A-Za-z_][0-9A-Za-z_]*/),
    fallback: () => token.immediate(/[^}A-Za-z_\n][^}\n]*/),
  },
})
