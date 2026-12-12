# saivanbot

Пример Telegram-бота предложки на Go, на примере моей предложки [@saivanbot](https://t.me/saivanbot)

## Функции

- Отправка админу текста, фото, видео (включая альбомы/медиагруппы) и любых других типов сообщений.
- Ответ админа на предложку через кнопку **«Ответить»** (можно отвечать текстом, фото, видео и т.д.).
- Удаление предложки кнопкой **«Удалить»** (удаляет и контент предложки, и панель управления у админа).
- Блокировка пользователя кнопкой **«Заблокировать»** и управление чёрным списком через `/blocked`.

## Собрать единый файл и запуск

1. Скопируйте репозиторий к себе локально:

   `git clone https://github.com/saivan4ick/saivanbot`

2. Измените `.env.example` в `.env` и заполните `BOT_TOKEN` и `ADMIN_ID`:

   ```env
   BOT_TOKEN=
   ADMIN_ID=
   ```

   **BOT_TOKEN** берется в боте [BotFather](https://t.me/BotFather).

   **ADMIN_ID** берется в боте [Get My ID](https://t.me/Getmyid_bot).

3. Соберите единый файл под свою систему

   **Windows:**

   ```bash
   go build -o tg_bot.exe ./cmd/bot
   ```

   **Linux:**

   ```bash
   go build -o tg_bot ./cmd/bot
   ```
   Запускайте свой получившийся файл
## Ручной запуск

1. Скопируйте репозиторий к себе локально:

   `git clone https://github.com/saivan4ick/saivanbot`

2. Измените `.env.example` в `.env` и заполните `BOT_TOKEN` и `ADMIN_ID`:

   ```env
   BOT_TOKEN=
   ADMIN_ID=
   ```

   **BOT_TOKEN** берется в боте [BotFather](https://t.me/BotFather).

   **ADMIN_ID** берется в боте [Get My ID](https://t.me/Getmyid_bot).

3. Установите зависимости и запустите:
   ```bash
   go mod tidy
   go run ./cmd/bot
   ```
