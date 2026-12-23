# frozen_string_literal: true

require "date"
require_relative "store"

module Report
  class Order < Store::Record
    include Comparable
    attr_reader :id, :total

    LIMIT = 50
    PATTERN = /\A[A-Z]{2}-\d+\z/i

    def initialize(id, total: 0, paid_at: nil)
      super()
      @id = id
      @total = total
      @paid_at = paid_at
    end

    def self.find(id)
      raise ArgumentError, "编号不对：#{id}" unless id.match?(PATTERN)

      new(id, total: 12.5)
    end

    def paid?
      !@paid_at.nil? && @paid_at <= Date.today
    end

    def <=>(other)
      total <=> other.total
    end
  end

  # 按月汇总
  def self.by_month(orders)
    groups = orders.select(&:paid?).group_by { |order| order.id[0, 2] }
    groups.each do |month, list|
      sum = list.sum(&:total)
      puts "#{month}\t#{sum}" if sum > Order::LIMIT
    end
    { count: orders.size, kinds: %w[new paid], state: :done }
  rescue StandardError => e
    warn e.message
    false
  end
end
