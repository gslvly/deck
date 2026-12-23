// 批处理的语法，自己写的。cmd 本身就是按词读的，所以也只认词，不要求语句完整，什么都不会报错
module.exports = grammar({
  name: 'bat',
  // ^ 在行尾是接着写
  extras: ($) => [/[ \t\r\f\ufeff]/, $.continuation],
  rules: {
    document: ($) => repeat(choice($._statement, '\n')),
    continuation: () => /\^\r?\n/,
    _statement: ($) => choice($.remark, $.comment, $.echo, $.set, $.label, $.word, $.string, $.escape, $._reference, $._sign),
    _sign: () => /[()&|<>=,;@:%!]/,

    remark: ($) => prec.right(seq(alias(/rem/i, $.keyword), optional(alias(token.immediate(/[ \t.][^\n]*/), $.comment)))),
    comment: () => /:[ +,:;=][^\n]*/,
    label: ($) => seq(':', $.label_name),
    label_name: () => token.immediate(/[^\s+,:;=&|<>()"%!^][^\s&|<>()"%!^]*/),

    // echo 后面都是要显示的字，里面的词不算命令
    echo: ($) => prec.right(seq(choice(alias(/echo/i, $.keyword), seq(alias(token(prec(1, /echo[.:]/i)), $.echo_blank))), repeat($._shown))),
    _shown: ($) => choice($.text, $.string, $.escape, $._reference, /[(%!]/),

    set: ($) => prec.right(seq(alias(/set/i, $.keyword), optional(choice(
      seq(optional($.option), choice($.assignment, $.quoted)),
      seq(alias(/\/a/i, $.option), $.arithmetic),
    )))),
    option: () => /\/p/i,
    assignment: ($) => prec.right(seq($.name, optional(seq('=', repeat(choice($._shown, '=')))))),
    quoted: ($) => prec.right(seq('"', $.name, optional(seq('=', repeat($._inside))), optional($._close))),
    name: ($) => prec.right(repeat1(choice(/[^\s="%!&|<>()\/^][^\s="%!&|<>()^]*/, $._reference))),
    arithmetic: ($) => prec.right(repeat1(choice($.identifier, $.number, $._reference, /[-+*\/%&|<>=!~^(),"]/))),
    identifier: () => /[A-Za-z_][A-Za-z0-9_.]*/,
    number: () => /0[xX][0-9a-fA-F]+|[0-9]+/,

    // 没关上的引号到行尾为止
    string: ($) => prec.right(seq('"', repeat($._inside), optional($._close))),
    _close: () => token.immediate(prec(2, '"')),
    _inside: ($) => choice($.content, $._reference, $.percent, token.immediate(/[%!]/)),
    content: () => token.immediate(prec(1, /[^"%!\n]+/)),
    percent: () => '%%',

    // text 写在 word 前面：两个都行时算 text
    text: () => /[^\s"%!&|<>()^]+/,
    word: () => /[^\s"%!&|<>()^=,;@:][^\s"%!&|<>()^=,;]*/,
    escape: () => seq('^', token.immediate(/[^\r\n]/)),
    _reference: ($) => choice($.variable, $.parameter),
    variable: () => /%[^%\s"][^%\n]*%|![^!\s"%][^!\n"]*!/,
    parameter: () => token(prec(1, /%(~[adfnpstxzADFNPSTXZ]*(\$PATH:)?)?[0-9*]|%%(~[adfnpstxzADFNPSTXZ]*(\$PATH:)?)?[A-Za-z]/)),
  },
})
