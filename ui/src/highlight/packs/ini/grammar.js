// ini、cfg、conf 的语法，自己写的。这类文件写法五花八门，所以只认一个个词，不要求整行合规矩，什么都不会报错
module.exports = grammar({
  name: 'ini',
  extras: () => [/\s/],
  rules: {
    document: ($) => repeat(choice($.comment, $.section, $.setting, $.string, $._word, $._other)),
    comment: () => /[#;][^\r\n]*/,
    section: () => /\[[^\]\r\n]*\]/,
    setting: ($) => seq(alias($._word, $.name), '=', optional($.value)),
    // 没加引号的值到行尾为止，前面有空格的分号、井号是注释
    value: () => token.immediate(/[ \t]*[^\s"';#]([^\s;#]|[ \t]+[^\s;#]|[;#])*/),
    // 引号要在同一行里关上才算字符串，不然 don't 会把后面全染了
    string: () => /"[^"\r\n]*"|'[^'\r\n]*'/,
    _word: () => /[-.0-9A-Za-z_]+/,
    _other: () => /[^\s]/,
  },
})
