#include <stdio.h>
#include <stdlib.h>
#include <string.h>
#include <unistd.h>
#include <sys/socket.h>
#include <sys/un.h>

#define SOCKET_PATH "./echo.sock"
#define BUFFER_SIZE 1024

int main(void) {
    int sock_fd;
    struct sockaddr_un server_addr;
    char buffer[BUFFER_SIZE];
    const char *message = "Hello, UNIX Domain Socket!";

    // 1. ソケットの作成 (AF_UNIX, SOCK_STREAM)
    sock_fd = socket(AF_UNIX, SOCK_STREAM, 0);
    if (sock_fd == -1) {
        perror("socket");
        exit(EXIT_FAILURE);
    }

    // 2. サーバーアドレス構造体の設定
    memset(&server_addr, 0, sizeof(server_addr));
    server_addr.sun_family = AF_UNIX;
    strncpy(server_addr.sun_path, SOCKET_PATH, sizeof(server_addr.sun_path) - 1);

    // 3. サーバーへ接続
    if (connect(sock_fd, (struct sockaddr *)&server_addr, sizeof(server_addr)) == -1) {
        perror("connect");
        close(sock_fd);
        exit(EXIT_FAILURE);
    }

    printf("サーバーに接続しました (%s)\n", SOCKET_PATH);

    // 4. メッセージの送信
    if (write(sock_fd, message, strlen(message)) == -1) {
        perror("write");
        close(sock_fd);
        exit(EXIT_FAILURE);
    }
    printf("送信: %s\n", message);

    // 5. エコー応答の受信
    ssize_t num_bytes = read(sock_fd, buffer, BUFFER_SIZE - 1);
    if (num_bytes == -1) {
        perror("read");
        close(sock_fd);
        exit(EXIT_FAILURE);
    }

    // 受信データの末尾にヌル文字を追加して文字列化
    buffer[num_bytes] = '\0';
    printf("受信: %s\n", buffer);

    // 6. ソケットを閉じる
    close(sock_fd);

    return 0;
}
