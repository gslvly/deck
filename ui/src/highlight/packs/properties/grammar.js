// Java .properties 的语法，自己写的。现成的那份碰到 ${sys:a.b}_c 会报错
module.exports = grammar({
  name: 'properties',
  extras: () => [/[ \t\r\f\ufeff]/],
  rules: {
    document: ($) => seq(optional($._line), repeat(seq('\n', optional($._line)))),
    _line: ($) => choice($.comment, $.property),
    comment: () => /[#!][^\n]*/,
    property: ($) => prec.right(seq(choice($.key, $._separator), repeat($._separator), optional($.value))),
    key: () => /([^\s=:#!\\]|\\[^\r\n])([^\s=:\\]|\\[^\r\n])*/,
    _separator: () => token(prec(1, /[=:]/)),
    // 行尾的反斜杠是接着写
    value: () => /([^\\\r\n]|\\\r?\n|\\[^\r\n])+/,
  },
})
