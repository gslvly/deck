import Foundation

/// 下载的状态
enum DownloadState: Equatable {
    case waiting
    case running(progress: Double)
    case failed(message: String)
}

protocol DownloadDelegate: AnyObject {
    func download(_ item: Download, didChange state: DownloadState)
}

final class Download {
    static let maxRetry = 3
    private let url: URL
    private(set) var state: DownloadState = .waiting
    weak var delegate: DownloadDelegate?

    init(url: URL) {
        self.url = url
    }

    // 失败了隔一会儿再试
    @discardableResult
    func start(retry: Int = 0) async throws -> Data {
        guard retry < Download.maxRetry else {
            throw URLError(.timedOut)
        }
        do {
            let (data, response) = try await URLSession.shared.data(from: url)
            if let http = response as? HTTPURLResponse, http.statusCode != 200 {
                print("状态不对：\(http.statusCode)\n")
                return try await start(retry: retry + 1)
            }
            state = .running(progress: 1.0)
            return data
        } catch {
            state = .failed(message: error.localizedDescription)
            delegate?.download(self, didChange: state)
            throw error
        }
    }
}

#if os(macOS)
extension Download {
    var isDone: Bool { state == .running(progress: 1.0) }
}
#endif
