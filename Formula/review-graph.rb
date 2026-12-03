class ReviewGraph < Formula
  desc "Browse Git diffs by requirement in a standalone HTML report"
  homepage "https://github.com/noknov/review-graph"
  head "https://github.com/noknov/review-graph.git", branch: "main"
  license "MIT"

  depends_on "go" => :build

  def install
    system "go", "build", *std_go_args, "."
    pkgshare.install "skills/reviewgraph/SKILL.md"
  end

  test do
    assert_equal (pkgshare/"SKILL.md").read, shell_output("#{bin}/review-graph skill")
  end
end
