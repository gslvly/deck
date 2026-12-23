// Lua 文档注释（--- 开头那种，写类型用的）的语法，自己写的。一次只解析一行注释
module.exports = grammar({
  name: 'luadoc',
  extras: () => [/\s/],
  rules: {
    document: ($) => seq('---', optional(choice($._line, $.note))),
    _line: ($) => choice(
      seq(alias(/@(param|field|cast|alias|enum)/, $.tag), optional($.name), repeat($._type)),
      seq(alias('@generic', $.tag), optional(alias($.name, $.generic)), repeat($._type)),
      seq(alias('@diagnostic', $.tag), optional(alias($.name, $.action)), repeat($._type)),
      seq($.tag, repeat($._type)),
    ),
    tag: () => /@[a-z]+|\|[ \t]*[+>]?/,
    name: () => token(prec(1, /[A-Za-z_][-0-9A-Za-z_.]*/)),
    _type: ($) => choice($.function, $.string, $.vararg, $.type, $.note, $._sign),
    function: ($) => prec.right(seq('fun', repeat(choice($.parameter, $.string, $.vararg, $.type, $._sign)))),
    parameter: ($) => seq(alias($.type, $.name), optional('?'), ':'),
    vararg: () => '...',
    type: () => /[-*.0-9<>A-Z\[\]_a-z][-*,.0-9<>A-Z\[\]_a-z]*/,
    string: () => /"[^"\n]*"|'[^'\n]*'|`[^`\n]*`/,
    note: () => /#.*/,
    _sign: () => /[^\s]/,
  },
})
