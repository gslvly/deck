// JSON 的语法，在官方 tree-sitter-json 0.24.8（MIT）上改的：多认 JSON5 的写法（单引号、不加引号的键、末尾逗号、十六进制等），注释官方就认
const list = (item) => seq(repeat(seq(item, ',')), optional(item))

module.exports = grammar({
  name: 'json',
  extras: ($) => [/[\s\ufeff]/, $.comment],
  word: ($) => $.identifier,
  rules: {
    document: ($) => repeat($._value),
    _value: ($) => choice($.object, $.array, $.number, $.string, $.true, $.false, $.null),
    object: ($) => seq('{', list($.pair), '}'),
    pair: ($) => seq(field('key', choice($.string, $.identifier)), ':', field('value', $._value)),
    array: ($) => seq('[', list($._value), ']'),
    string: ($) => choice(
      seq('"', repeat(choice(alias(token.immediate(prec(1, /[^\\"\n]+/)), $.string_content), $.escape_sequence)), token.immediate('"')),
      seq("'", repeat(choice(alias(token.immediate(prec(1, /[^\\'\n]+/)), $.string_content), $.escape_sequence)), token.immediate("'")),
    ),
    escape_sequence: () => token.immediate(/\\(u[0-9a-fA-F]{4}|x[0-9a-fA-F]{2}|\r?\n|[^\r\n])/),
    identifier: () => /[\p{L}_$][\p{L}\p{N}_$]*/,
    number: () => token(choice(/[-+]?(\d+(\.\d*)?|\.\d+)([eE][-+]?\d+)?/, /[-+]?0[xX][0-9a-fA-F]+/, /[-+](Infinity|NaN)/, 'Infinity', 'NaN')),
    true: () => 'true',
    false: () => 'false',
    null: () => 'null',
    comment: () => token(choice(/\/\/[^\n]*/, /\/\*[^*]*\*+([^\/*][^*]*\*+)*\//)),
  },
})
