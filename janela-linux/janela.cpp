// poe2-flipping-janela: janela do Flipping PoE2 no Linux.
// Usa o Qt WebEngine do sistema (o mesmo motor web do KDE). O binário vai
// embutido no programa poe2-flipping, que o extrai para ~/.cache e o abre.
// Uso: poe2-flipping-janela http://127.0.0.1:PORTA/ [caminho-do-icone.png]
#include <QAction>
#include <QApplication>
#include <QDesktopServices>
#include <QDir>
#include <QIcon>
#include <QKeySequence>
#include <QMainWindow>
#include <QStandardPaths>
#include <QWebEngineNewWindowRequest>
#include <QWebEnginePage>
#include <QWebEngineProfile>
#include <QWebEngineSettings>
#include <QWebEngineView>
#include <cstdio>

// Página que só navega dentro da própria interface local; qualquer link
// externo (poe.ninja, ajuda) abre no navegador padrão.
class Pagina : public QWebEnginePage {
public:
    Pagina(QWebEngineProfile *perfil, QObject *pai, QUrl origem) : QWebEnginePage(perfil, pai), origem_(origem) {}
protected:
    bool acceptNavigationRequest(const QUrl &url, NavigationType, bool principal) override {
        if (!principal || url.adjusted(QUrl::RemovePath | QUrl::RemoveQuery | QUrl::RemoveFragment) == origem_)
            return true;
        QDesktopServices::openUrl(url);
        return false;
    }
private:
    QUrl origem_;
};

int main(int argc, char **argv) {
    if (argc < 2) {
        std::fprintf(stderr, "uso: %s URL [icone.png]\n", argv[0]);
        return 2;
    }
    QByteArray flags = qgetenv("QTWEBENGINE_CHROMIUM_FLAGS");
    // Igual ao Go Nate: com a GPU da NVIDIA, maximizar podia derrubar o
    // processo de desenho (eglSwapBuffers 0x3003). PF_GPU=1 volta ao normal.
    if (qgetenv("PF_GPU") != "1") flags += " --disable-gpu-compositing";
    qputenv("QTWEBENGINE_CHROMIUM_FLAGS", flags);
    if (!qgetenv("WAYLAND_DISPLAY").isEmpty() && qgetenv("QT_QPA_PLATFORM").isEmpty())
        qputenv("QT_QPA_PLATFORM", "wayland;xcb");

    QApplication::setApplicationName("poe2-flipping");
    QApplication::setApplicationDisplayName("Flipping PoE2");
    QApplication::setDesktopFileName("poe2-flipping");   // casa com o .desktop (ícone na barra de tarefas)
    QApplication app(argc, argv);
    const QUrl url(QString::fromLocal8Bit(argv[1]));
    const QUrl origem = url.adjusted(QUrl::RemovePath | QUrl::RemoveQuery | QUrl::RemoveFragment);

    QIcon icone = QIcon::fromTheme("poe2-flipping");
    if (argc >= 3) icone = QIcon(QString::fromLocal8Bit(argv[2]));
    app.setWindowIcon(icone);

    // Perfil persistente (guarda o gold digitado e os filtros) em ~/.local/share/poe2-flipping/webengine
    QString dados = QStandardPaths::writableLocation(QStandardPaths::GenericDataLocation) + "/poe2-flipping/webengine";
    QDir().mkpath(dados);
    auto *perfil = new QWebEngineProfile("poe2-flipping", &app);
    perfil->setPersistentStoragePath(dados);
    perfil->setCachePath(dados + "/cache");
    perfil->setHttpCacheType(QWebEngineProfile::MemoryHttpCache);

    QMainWindow janela;
    janela.setWindowTitle("Flipping PoE2");
    janela.setWindowIcon(icone);
    janela.resize(1280, 900);
    janela.setMinimumSize(760, 520);

    auto *view = new QWebEngineView(&janela);
    auto *pagina = new Pagina(perfil, view, origem);
    view->setPage(pagina);
    janela.setCentralWidget(view);

    // Atalhos: F5 recarrega a tela; Ctrl + / Ctrl - / Ctrl 0 mudam o zoom.
    auto atalho = [&](QKeySequence tecla, auto func) {
        auto *a = new QAction(&janela);
        a->setShortcut(tecla);
        a->setShortcutContext(Qt::WindowShortcut);
        QObject::connect(a, &QAction::triggered, func);
        janela.addAction(a);
    };
    atalho(QKeySequence(Qt::Key_F5), [view] { view->reload(); });
    atalho(QKeySequence::ZoomIn, [view] { view->setZoomFactor(qMin(2.0, view->zoomFactor() + 0.1)); });
    atalho(QKeySequence(Qt::CTRL | Qt::Key_Equal), [view] { view->setZoomFactor(qMin(2.0, view->zoomFactor() + 0.1)); });
    atalho(QKeySequence::ZoomOut, [view] { view->setZoomFactor(qMax(0.5, view->zoomFactor() - 0.1)); });
    atalho(QKeySequence(Qt::CTRL | Qt::Key_0), [view] { view->setZoomFactor(1.0); });

    QObject::connect(pagina, &QWebEnginePage::newWindowRequested, [](QWebEngineNewWindowRequest &r) {
        QDesktopServices::openUrl(r.requestedUrl());
    });
    QObject::connect(pagina, &QWebEnginePage::windowCloseRequested, &janela, &QMainWindow::close);

    view->load(url);
    janela.show();
    return app.exec();
}
