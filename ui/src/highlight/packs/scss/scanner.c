// 每一句开头往后看：先碰到花括号的是规则，先碰到分号的是一句话。两种记号都不占字
#include "tree_sitter/parser.h"

enum { RULE_START, STATEMENT_START, STATEMENT_END, NEVER };

void *tree_sitter_scss_external_scanner_create(void) { return 0; }
void tree_sitter_scss_external_scanner_destroy(void *p) { (void)p; }
unsigned tree_sitter_scss_external_scanner_serialize(void *p, char *b) { (void)p; (void)b; return 0; }
void tree_sitter_scss_external_scanner_deserialize(void *p, const char *b, unsigned n) { (void)p; (void)b; (void)n; }

static void next(TSLexer *l) { l->advance(l, false); }
static bool done(TSLexer *l) { return l->eof(l); }
static bool is_space(int32_t c) { return c == ' ' || (c >= 9 && c <= 13) || c == 0xfeff; }

// 站在引号上，走到关上的引号后面。普通引号不跨行，反引号可以
static void skip_string(TSLexer *l) {
  int32_t quote = l->lookahead;
  for (next(l); !done(l) && l->lookahead != quote; next(l)) {
    if (quote != '`' && l->lookahead == '\n') return;
    if (l->lookahead == '\\') { next(l); if (done(l)) return; }
  }
  if (!done(l)) next(l);
}

// 站在第一个斜杠后面，是注释就跳过去
static void skip_comment(TSLexer *l) {
  if (l->lookahead == '/') {
    while (!done(l) && l->lookahead != '\n') next(l);
  } else if (l->lookahead == '*') {
    next(l);
    for (int32_t last = 0; !done(l) && !(last == '*' && l->lookahead == '/'); next(l)) last = l->lookahead;
    if (!done(l)) next(l);
  }
}

static bool is_rule(TSLexer *l) {
  int parens = 0, braces = 0;
  int32_t a = 0, b = 0, c = 0; // 前三个字，认 url( 用
  while (!done(l)) {
    int32_t ch = l->lookahead;
    if (ch == '"' || ch == '\'') { skip_string(l); a = b = c = 0; continue; }
    next(l);
    if (ch == '/') skip_comment(l);
    else if (ch == '\\') { if (!done(l)) next(l); }
    else if (ch == '#' && l->lookahead == '{') {
      // 里面还能再套 #{}
      for (int depth = 0; !done(l) && l->lookahead != ';'; next(l)) {
        if (l->lookahead == '{') depth++;
        else if (l->lookahead == '}' && !--depth) { next(l); break; }
      }
    } else if (ch == '(') {
      parens++;
      // 网址里的 // 不是注释
      if ((a | 32) == 'u' && (b | 32) == 'r' && (c | 32) == 'l' && l->lookahead != '"' && l->lookahead != '\'')
        while (!done(l) && l->lookahead != ')' && l->lookahead != '\n') next(l);
    } else if (ch == ')') { if (parens) parens--; }
    else if (ch == '{') { if (!parens) return true; braces++; }
    else if (ch == '}') { if (!braces) return false; braces--; }
    else if (ch == ';' && !parens) return false;
    a = b; b = c; c = ch;
  }
  return false;
}

bool tree_sitter_scss_external_scanner_scan(void *p, TSLexer *l, const bool *valid) {
  (void)p;
  if (valid[NEVER]) return false; // 正在出错恢复，别添乱
  while (!done(l) && is_space(l->lookahead)) l->advance(l, true);
  l->mark_end(l);
  if (valid[STATEMENT_END] && (done(l) || l->lookahead == '}')) { l->result_symbol = STATEMENT_END; return true; }
  if (!valid[RULE_START] || done(l) || l->lookahead == '}' || l->lookahead == ';') return false;
  if (l->lookahead == '/') return false; // 开头是注释，先让它过去
  l->result_symbol = is_rule(l) ? RULE_START : STATEMENT_START;
  return true;
}
