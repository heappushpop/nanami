const input = document.querySelector("input[autofocus]");

if (input !== null) {
    input.select();
}

async function online() {
    let response = await fetch("/api/online");

    if (!response.ok) {
        return;
    }

    response = await response.json();

    const emails = new Set(response.emails);

    clients.forEach(client => {
        if (emails.has(client.dataset.email)) {
            client.classList.add("clients__client--online");
        } else {
            client.classList.remove("clients__client--online");
        }
    });
}

const clients = document.querySelectorAll(".clients__client");

if (clients.length > 0) {
    await online();

    setInterval(async () => {
        await online();
    }, 3000)

    clients.forEach(client => {
        const copyButton = client.querySelector(".clients__copy");

        copyButton.addEventListener("click", async event => {
            await navigator.clipboard.writeText(client.dataset.link);
        });

        const deleteButton = client.querySelector(".clients__delete");

        deleteButton.addEventListener("click", event => {
            const deleteModal = document.querySelector("#delete-modal");

            deleteModal.querySelector('input[name="email"]').value = client.dataset.email;
        });
    });
}

const newModal = document.querySelector("#new-modal");

if (newModal !== null) {
    if (newModal.dataset.errors !== undefined) {
        newModal.showModal();
    }
}
