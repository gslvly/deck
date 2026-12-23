// Less 的语法。选择器和属性长得一样（a:hover 和 color:red），靠 scanner.c 往后看是花括号还是分号来分
const NAME = /[a-zA-Z_\u0080-\uffff-][\w\u0080-\uffff-]*/

module.exports = grammar({
  name: 'less',
  externals: ($) => [$._rule_start, $._statement_start, $._statement_end, $._never],
  extras: ($) => [/\s/, '\ufeff', $.comment],
  word: ($) => $._name,
  rules: {
    stylesheet: ($) => repeat($._item),
    _item: ($) => choice($.rule, $.statement, ';'),
    block: ($) => seq('{', repeat($._item), '}'),

    // 后面跟花括号的
    rule: ($) => seq($._rule_start, optional(choice($.selectors, $.at_rule, $.detached)), $.block),
    selectors: ($) => seq(repeat1($._selector), optional($.guard)),
    at_rule: ($) => seq($.at_keyword, repeat($._value)),
    detached: ($) => seq($.variable, ':'),
    guard: ($) => seq('when', repeat1($._value)),
    _selector: ($) => choice(
      $.class, $.id, $.tag, $.pseudo, $.nesting, $.universal, $.attribute_selector, $.interpolation, $.name_part, $.percentage,
      $.arguments, $.string, '.', '#', ',', '>', '+', '~', '|', ':', '!',
    ),
    class: () => token(/\.[a-zA-Z_\u0080-\uffff-]([\w\u0080-\uffff-]|\\[^\n])*/),
    id: () => token(/#[a-zA-Z_\u0080-\uffff-][\w\u0080-\uffff-]*/),
    tag: ($) => $._name,
    nesting: () => '&',
    universal: () => '*',
    // 接在 & 和 @{x} 后面的半截名字
    name_part: () => token.immediate(/[\w\u0080-\uffff-]+/),
    pseudo: ($) => prec.right(seq(field('name', alias(token(/::?[a-zA-Z-]+/), $.pseudo_name)), optional($.pseudo_arguments))),
    pseudo_arguments: ($) => seq(token.immediate('('), repeat(choice($._selector, $.number)), ')'),
    // @keyframes 里的
    percentage: () => token(prec(2, /\d+(\.\d+)?%/)),
    attribute_selector: ($) => seq('[', alias($._name, $.attribute_name), optional(seq(choice('=', '~=', '|=', '^=', '$=', '*='), choice($.string, $.escaped, $.plain_value, $.number, $.interpolation), optional($.plain_value))), ']'),

    // 到分号为止的。最后一句可以不写分号
    statement: ($) => seq($._statement_start, choice($.declaration, $.variable_declaration, $.at_statement, $.mixin_call, $.variable_call, $.function_call), choice(';', $._statement_end)),
    declaration: ($) => seq($.property, choice(':', '+:', '+_:'), repeat($._value)),
    property: ($) => seq(choice($._name, $.interpolation, '*'), repeat(choice($.name_part, $.interpolation))),
    variable_declaration: ($) => seq($.variable, ':', repeat($._value)),
    at_statement: ($) => seq($.at_keyword, repeat($._value)),
    variable_call: ($) => seq($.variable, $.arguments),
    mixin_call: ($) => seq(choice($.class, $.id, $.nesting, '.', '#'), repeat(choice($.class, $.id, $.pseudo, $.interpolation, $.name_part, $.tag, '>', '.', '#', $.arguments)), optional($.important), optional($.guard)),

    _value: ($) => choice(
      $.string, $.escaped, $.javascript, $.number, $.color, $.variable, $.interpolation, $.function_call, $.url, $.plain_value, $.important, $.arguments,
      $.lookup, $.class, $.nesting, $.operator, ',', ':', '.',
    ),
    arguments: ($) => seq('(', repeat(choice($._value, $.block, ';')), ')'),
    function_call: ($) => prec(1, seq(field('name', alias($._name, $.function_name)), alias(token.immediate('('), '('), repeat(choice($._value, $.block, ';')), ')')),
    url: ($) => seq(alias('url', $.function_name), alias(token.immediate('('), '('), optional(choice(repeat1(choice($.string, $.variable, $.escaped)), $.url_content)), ')'),
    url_content: () => token.immediate(prec(2, /[^\s"'@~)][^)"'\n]*/)),
    lookup: ($) => seq('[', optional(choice($.variable, $.plain_value)), ']'),
    plain_value: ($) => choice($._name, /\\[^\s;]+/),
    variable: () => token(/@@?[a-zA-Z_\d\u0080-\uffff-][\w\u0080-\uffff-]*|\$[a-zA-Z_-][\w-]*/),
    at_keyword: () => token(prec(1, /@(-[a-z]+-)?(media|supports|keyframes|font-face|import|charset|namespace|plugin|page|container|layer|property|counter-style|viewport|document|font-feature-values)/)),
    important: () => token(/!\s*[a-zA-Z]+/),
    interpolation: ($) => seq('@{', $.variable_name, '}'),
    variable_name: () => token.immediate(/[\w-]+/),
    number: ($) => seq(choice(token(prec(1, /[+-]?(\d+(\.\d+)?|\.\d+)([eE][+-]?\d+)?/)), token(prec(1, /\d+n/))), optional($.unit)),
    unit: () => token.immediate(/%|[a-zA-Z]+/),
    color: () => token(/#[\da-fA-F]{3,8}/),
    operator: () => token(choice('+', '-', '*', '/', '=', '<', '>', '>=', '=<', '<=', '%', '|', '~=')),

    escaped: ($) => seq('~', choice($.string, $.javascript)),
    javascript: ($) => seq('`', repeat(choice(token.immediate(prec(1, /([^`@]|@[^{`])+/)), token.immediate('@'), $._string_interpolation)), token.immediate('`')),
    string: ($) => choice(
      seq('"', repeat(choice(alias(token.immediate(prec(1, /([^"\\\n@]|@[^{"\n\\])+/)), $.string_content), alias(token.immediate('@'), $.string_content), $.escape, $._string_interpolation)), token.immediate('"')),
      seq("'", repeat(choice(alias(token.immediate(prec(1, /([^'\\\n@]|@[^{'\n\\])+/)), $.string_content), alias(token.immediate('@'), $.string_content), $.escape, $._string_interpolation)), token.immediate("'")),
    ),
    _string_interpolation: ($) => alias($._immediate_interpolation, $.interpolation),
    _immediate_interpolation: ($) => seq(alias(token.immediate('@{'), '@{'), $.variable_name, token.immediate('}')),
    escape: () => token.immediate(/\\([\da-fA-F]{1,6}|[\s\S])/),

    comment: () => token(choice(/\/\/[^\n]*/, /\/\*([^*]|\*+[^*/])*(\*+\/)?/)),
    _name: () => NAME,
  },
})
