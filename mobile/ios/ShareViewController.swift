import UIKit

// Both targets must be signed for the same App Group. Nothing is written
// until the user reviews the text and taps Save.
@objc(ShareViewController)
final class ShareViewController: UIViewController {
    private let note = UITextView()
    private let status = UILabel()
    private let save = UIButton(type: .system)

    override func viewDidLoad() {
        super.viewDidLoad()
        view.backgroundColor = .systemBackground
        preferredContentSize = CGSize(width: 400, height: 330)
        note.font = .preferredFont(forTextStyle: .body)
        note.accessibilityLabel = "Shared text"
        status.numberOfLines = 0
        status.font = .preferredFont(forTextStyle: .footnote)
        status.text = "Add to NotepadGo"
        let cancel = UIButton(type: .system)
        cancel.setTitle("Cancel", for: .normal)
        cancel.addTarget(self, action: #selector(close), for: .touchUpInside)
        save.setTitle("Save", for: .normal)
        save.isEnabled = false
        save.addTarget(self, action: #selector(writeNote), for: .touchUpInside)
        let header = UIStackView(arrangedSubviews: [cancel, UIView(), save])
        let stack = UIStackView(arrangedSubviews: [header, status, note])
        stack.axis = .vertical
        stack.spacing = 8
        stack.translatesAutoresizingMaskIntoConstraints = false
        view.addSubview(stack)
        let guide = view.safeAreaLayoutGuide
        NSLayoutConstraint.activate([
            stack.topAnchor.constraint(equalTo: guide.topAnchor, constant: 8),
            stack.leadingAnchor.constraint(equalTo: guide.leadingAnchor, constant: 16),
            stack.trailingAnchor.constraint(equalTo: guide.trailingAnchor, constant: -16),
            stack.bottomAnchor.constraint(equalTo: view.keyboardLayoutGuide.topAnchor, constant: -8),
            header.heightAnchor.constraint(equalToConstant: 44)
        ])
        let items = extensionContext?.inputItems as? [NSExtensionItem] ?? []
        let providers = items.flatMap { $0.attachments ?? [] }
        if let provider = providers.first(where: { $0.canLoadObject(ofClass: NSString.self) }) {
            provider.loadObject(ofClass: NSString.self) { [weak self] value, _ in
                self?.showText(value as? String)
            }
        } else if let provider = providers.first(where: { $0.canLoadObject(ofClass: NSURL.self) }) {
            provider.loadObject(ofClass: NSURL.self) { [weak self] value, _ in
                self?.showText((value as? NSURL)?.absoluteString)
            }
        } else {
            showText(items.first?.attributedContentText?.string)
        }
    }

    private func showText(_ text: String?) {
        DispatchQueue.main.async {
            guard let text, !text.isEmpty else {
                self.status.text = "Couldn’t read the shared text."
                return
            }
            self.note.text = text
            self.save.isEnabled = true
        }
    }

    @objc private func close() {
        extensionContext?.cancelRequest(withError: CocoaError(.userCancelled))
    }

    @objc private func writeNote() {
        guard let text = note.text, !text.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty,
              text.utf8.count <= 4 * 1024 * 1024 else {
            status.text = "Enter text up to 4 MiB."
            return
        }
        let fm = FileManager.default
        guard let root = fm.containerURL(forSecurityApplicationGroupIdentifier: "group.com.culuagrok.notepadgo") else {
            status.text = "Sharing requires the NotepadGo App Group. Check the signing profiles."
            return
        }
        do {
            let dir = root.appendingPathComponent("SharedNotes", isDirectory: true)
            try fm.createDirectory(at: dir, withIntermediateDirectories: true)
            let name = String(format: "%016llx.txt", UInt64.random(in: .min ... .max))
            try Data(text.utf8).write(to: dir.appendingPathComponent(name), options: [.atomic, .completeFileProtection])
            save.isEnabled = false
            extensionContext?.completeRequest(returningItems: nil)
        } catch {
            status.text = "Couldn’t save this note. Check available storage and try again."
        }
    }
}
