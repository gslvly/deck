// 几种图形，算面积
#include <memory>
#include <string>
#include <vector>

namespace shapes {

constexpr double kPi = 3.14159;

class Shape {
 public:
  explicit Shape(std::string name) : name_(std::move(name)) {}
  virtual ~Shape() = default;
  virtual double Area() const = 0;
  const std::string& name() const { return name_; }

 private:
  std::string name_;
};

class Circle final : public Shape {
 public:
  Circle(double r) : Shape("circle"), r_(r) {}
  double Area() const override { return kPi * r_ * r_; }

 private:
  double r_ = 1.0;
};

/* 加起来，空的不算 */
template <typename T>
double Total(const std::vector<std::unique_ptr<T>>& all) {
  double sum = 0;
  for (const auto& one : all) {
    if (one == nullptr) continue;
    sum += one->Area();
  }
  return sum;
}

int Run() {
  std::vector<std::unique_ptr<Shape>> all;
  all.push_back(std::make_unique<Circle>(2.5));
  auto count = static_cast<int>(all.size());
  try {
    printf("%d: %.2f\n", count, Total(all));
  } catch (const std::exception& e) {
    return -1;
  }
  return 0;
}

}  // namespace shapes
