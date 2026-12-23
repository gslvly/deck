// SCSS 的语法，做法和 ../less 一样：选择器和属性靠 scanner.c 往后看是花括号还是分号来分
const NAME = /-?[a-zA-Z_\u0080-\uffff]([\w\u0080-\uffff-]|\\[^\n])*|--[\w\u0080-\uffff-]*/
const string = ($, quote, text) => seq(quote, repeat(choice(
  alias(token.immediate(prec(1, text)), $.string_content), alias(token.immediate('#'), $.string_content), $.escape, alias($._immediate_interpolation, $.interpolation),
)), token.immediate(quote))

module.exports = grammar({
  name: 'scss',
  externals: ($) => [$._rule_start, $._statement_start, $._statement_end, $._never],
  extras: ($) => [/\s/, '\ufeff', $.comment],
  word: ($) => $._name,
  rules: {
    stylesheet: ($) => repeat($._item),
    _item: ($) => choice($.rule, $.statement, ';'),
    block: ($) => seq('{', repeat($._item), '}'),

    // 后面跟花括号的
    rule: ($) => seq($._rule_start, optional(choice($.selectors, $.at_root, $.at_rule)), $.block),
    selectors: ($) => repeat1($._selector),
    at_root: ($) => seq(alias('@at-root', $.at_keyword), repeat($._selector)),
    at_rule: ($) => seq($.at_keyword, repeat($._value)),
    _selector: ($) => choice(
      $.class, $.id, $.placeholder, $.tag, $.pseudo, $.nesting, $.universal, $.attribute_selector, $.interpolation, $.name_part, $.percentage,
      $.arguments, '.', '#', '%', ',', '>', '+', '~', '|', '/', ':', '::', '-',
    ),
    class: () => token(/\.-*[a-zA-Z_\u0080-\uffff]([\w\u0080-\uffff-]|\\[^\n])*/),
    id: () => token(/#-*[a-zA-Z_\u0080-\uffff][\w\u0080-\uffff-]*/),
    placeholder: () => token(/%[a-zA-Z_\u0080-\uffff-][\w\u0080-\uffff-]*/),
    tag: ($) => $._name,
    nesting: () => '&',
    universal: () => '*',
    // 接在 & 和 #{x} 后面的半截名字
    name_part: () => token.immediate(/[\w\u0080-\uffff-]+/),
    pseudo: ($) => prec.right(seq(field('name', alias(token(/::?-?[a-zA-Z][a-zA-Z-]*/), $.pseudo_name)), optional($.pseudo_arguments))),
    pseudo_arguments: ($) => seq(token.immediate('('), repeat(choice($._selector, $.number, $.variable)), ')'),
    // @keyframes 里的
    percentage: () => token(prec(2, /\d+(\.\d+)?%/)),
    attribute_selector: ($) => seq('[', repeat1(choice(alias($._name, $.attribute_name), $.interpolation, $.name_part)), optional(seq(choice('=', '~=', '|=', '^=', '$=', '*='), choice($.string, $.plain_value, $.number, $.interpolation), optional($.plain_value))), ']'),

    // 到分号为止的。最后一句可以不写分号
    statement: ($) => seq($._statement_start, choice($.declaration, $.variable_declaration, $.at_statement, $.extend, $._stray), choice(';', $._statement_end)),
    declaration: ($) => seq($.property, ':', repeat($._value)),
    property: ($) => seq(choice($._name, $.interpolation, '*'), repeat(choice($.name_part, $.interpolation))),
    variable_declaration: ($) => seq(choice($.variable, $.module_variable), ':', repeat($._value)),
    at_statement: ($) => seq($.at_keyword, repeat($._value)),
    extend: ($) => seq(alias('@extend', $.at_keyword), repeat1(choice($._selector, $.flag))),
    // 还没写完的
    _stray: ($) => prec(-1, choice($.property, $.variable, $.class, $.nesting)),

    _value: ($) => choice(
      $.string, $.number, $.color, $.variable, $.module_variable, $.interpolation, $.function_call, $.url, $.plain_value, $.flag, $.arguments,
      $.list, $.nesting, $.operator, ',', ':',
    ),
    arguments: ($) => seq('(', repeat(choice($._value, ';')), ')'),
    // [a b]，grid 的行名也是这样写
    list: ($) => seq('[', repeat($._value), ']'),
    module_variable: ($) => seq(alias($._name, $.module), token.immediate('.'), alias(token.immediate(/\$[\w\u0080-\uffff-]+/), $.variable)),
    _module_name: ($) => seq(alias($._name, $.module), token.immediate('.'), alias(token.immediate(/[a-zA-Z_-][\w-]*/), $.function_name)),
    function_call: ($) => prec(1, seq(choice(alias($._name, $.function_name), $._module_name), alias(token.immediate('('), '('), repeat(choice($._value, ';')), ')')),
    url: ($) => seq(alias('url', $.function_name), alias(token.immediate('('), '('), optional(choice(repeat1($._value), $.url_content)), ')'),
    url_content: () => token.immediate(prec(2, /[^\s"'$#)][^)"'\n$(]*/)),
    // 后面没括号的 a.b，比如 @include a.b;
    plain_value: ($) => choice($._name, $._module_name, /\\[^\s;]+/),
    variable: () => token(/\$[a-zA-Z_\u0080-\uffff-][\w\u0080-\uffff-]*/),
    at_keyword: () => token(/@-?[a-zA-Z][a-zA-Z-]*/),
    flag: () => token(/!\s*[a-zA-Z]+/),
    interpolation: ($) => seq('#{', repeat($._value), '}'),
    _immediate_interpolation: ($) => seq(alias(token.immediate('#{'), '#{'), repeat($._value), '}'),
    number: ($) => seq(choice(token(prec(1, /[+-]?(\d+(\.\d+)?|\.\d+)([eE][+-]?\d+)?/)), token(prec(1, /\d+n/))), optional($.unit)),
    unit: () => token.immediate(/%|[a-zA-Z]+/),
    color: () => token(/#[\da-fA-F]{3,8}/),
    operator: () => token(choice('+', '-', '*', '/', '=', '==', '!=', '<', '>', '>=', '<=', '%', '|', '...', '.', '?', '~', '!', '@')),

    string: ($) => choice(string($, '"', /([^"\\\n#]|#[^{"\n\\])+/), string($, "'", /([^'\\\n#]|#[^{'\n\\])+/)),
    escape: () => token.immediate(/\\([\da-fA-F]{1,6}|[\s\S])/),
    comment: () => token(choice(/\/\/[^\n]*/, /\/\*([^*]|\*+[^*/])*(\*+\/)?/)),
    _name: () => NAME,
  },
})
