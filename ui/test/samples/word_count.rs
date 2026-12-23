//! 数一数每个词出现几次
use std::collections::HashMap;
use std::fs::File;
use std::io::{self, BufRead, BufReader};

const MIN_LEN: usize = 2;

/// 一个词和它的次数
#[derive(Debug, Clone, PartialEq)]
pub struct Word<'a> {
    text: &'a str,
    count: u32,
}

pub trait Rank {
    fn top(&self, n: usize) -> Vec<(String, u32)>;
}

#[derive(Default)]
pub struct Counter {
    words: HashMap<String, u32>,
}

impl Counter {
    pub fn read(path: &str) -> io::Result<Self> {
        let mut counter = Counter::default();
        // 一行一行读，不一次读进来
        for line in BufReader::new(File::open(path)?).lines() {
            let line = line?;
            for word in line.split(|c: char| !c.is_alphanumeric()) {
                if word.len() < MIN_LEN {
                    continue;
                }
                *counter.words.entry(word.to_lowercase()).or_insert(0) += 1;
            }
        }
        Ok(counter)
    }
}

impl Rank for Counter {
    fn top(&self, n: usize) -> Vec<(String, u32)> {
        let mut all: Vec<_> = self.words.clone().into_iter().collect();
        all.sort_by(|a, b| b.1.cmp(&a.1));
        all.truncate(n);
        all
    }
}

fn main() {
    match Counter::read("a.txt") {
        Ok(c) => println!("{:?}\n", c.top(10)),
        Err(e) => eprintln!("读不了：{}", e),
    }
}
